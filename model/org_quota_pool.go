package model

import (
	"errors"

	"gorm.io/gorm"
)

// OrgQuotaPool is the shared quota pool a member spends from when its
// allocation mode is inherit. The pool is either a team that still holds its
// own allocation or the department above it.
type OrgQuotaPool struct {
	Scope     string
	ScopeId   int
	Name      string
	Available int64
}

// Pool scopes used by OrgQuotaPool.Scope and by consumption logs.
const (
	OrgQuotaPoolScopeTeam       = "team"
	OrgQuotaPoolScopeDepartment = "department"
)

var (
	// ErrOrgQuotaUnconfigured means the member inherits, but no unit above it
	// has a budget. Inheriting without a funded parent would be unbounded, so
	// the request is rejected instead of silently allowing it.
	ErrOrgQuotaUnconfigured = errors.New("no quota is configured on the parent organization unit")
)

// ResolveOrgQuotaPool returns the pool a user spends from, or nil when the user
// is funded by its own wallet. A user inherits the team it belongs to; when
// that team also inherits, or the user has no team, the department is used.
func ResolveOrgQuotaPool(userId int) (*OrgQuotaPool, error) {
	var user User
	if err := DB.Select("id", "department_id", "team_id", "allocation_mode").
		First(&user, userId).Error; err != nil {
		return nil, err
	}
	if NormalizeAllocationMode(user.AllocationMode) != AllocationModeInherit {
		return nil, nil
	}

	if user.TeamId > 0 {
		var team Team
		if err := DB.Select("id", "name", "department_id", "allocation_mode",
			"quota_allocated", "quota_granted", "quota_used").
			First(&team, user.TeamId).Error; err != nil {
			return nil, err
		}
		if NormalizeAllocationMode(team.AllocationMode) != AllocationModeInherit {
			if team.QuotaAllocated <= 0 {
				return nil, ErrOrgQuotaUnconfigured
			}
			return &OrgQuotaPool{
				Scope:     OrgQuotaPoolScopeTeam,
				ScopeId:   int(team.Id),
				Name:      team.Name,
				Available: team.QuotaAllocated - team.QuotaGranted - team.QuotaUsed,
			}, nil
		}
	}

	if user.DepartmentId <= 0 {
		return nil, ErrOrgQuotaUnconfigured
	}
	var department Department
	if err := DB.Select("id", "name", "quota_budget", "quota_allocated", "quota_used").
		First(&department, user.DepartmentId).Error; err != nil {
		return nil, err
	}
	if department.QuotaBudget <= 0 {
		return nil, ErrOrgQuotaUnconfigured
	}
	return &OrgQuotaPool{
		Scope:     OrgQuotaPoolScopeDepartment,
		ScopeId:   int(department.Id),
		Name:      department.Name,
		Available: department.QuotaBudget - department.QuotaAllocated - department.QuotaUsed,
	}, nil
}

// TryReserveOrgQuota atomically adds amount to the used counter of the pool.
// The condition and the increment run in one statement, so concurrent requests
// can never both pass the check and overspend the pool. A false result means
// the pool does not have enough quota left and nothing was written.
func TryReserveOrgQuota(scope string, scopeId int, amount int64) (bool, error) {
	if amount <= 0 {
		return true, nil
	}
	var result *gorm.DB
	switch scope {
	case OrgQuotaPoolScopeTeam:
		result = DB.Model(&Team{}).
			Where("id = ? AND quota_allocated - quota_granted - quota_used >= ?", scopeId, amount).
			UpdateColumn("quota_used", gorm.Expr("quota_used + ?", amount))
	case OrgQuotaPoolScopeDepartment:
		result = DB.Model(&Department{}).
			Where("id = ? AND quota_budget - quota_allocated - quota_used >= ?", scopeId, amount).
			UpdateColumn("quota_used", gorm.Expr("quota_used + ?", amount))
	default:
		return false, errors.New("unknown org quota pool scope: " + scope)
	}
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

// AdjustOrgQuotaUsed applies a signed change to the used counter. It is used
// when settling a difference and when refunding a reservation; the counter
// never drops below zero.
func AdjustOrgQuotaUsed(scope string, scopeId int, delta int64) error {
	if delta == 0 {
		return nil
	}
	expression := gorm.Expr("CASE WHEN quota_used + ? < 0 THEN 0 ELSE quota_used + ? END", delta, delta)
	switch scope {
	case OrgQuotaPoolScopeTeam:
		return DB.Model(&Team{}).Where("id = ?", scopeId).UpdateColumn("quota_used", expression).Error
	case OrgQuotaPoolScopeDepartment:
		return DB.Model(&Department{}).Where("id = ?", scopeId).UpdateColumn("quota_used", expression).Error
	default:
		return errors.New("unknown org quota pool scope: " + scope)
	}
}

// GetOrgQuotaPoolRemaining reads the remaining quota of a pool, used to report
// the current value in error messages and consumption logs.
func GetOrgQuotaPoolRemaining(scope string, scopeId int) (int64, error) {
	switch scope {
	case OrgQuotaPoolScopeTeam:
		var team Team
		if err := DB.Select("id", "quota_allocated", "quota_granted", "quota_used").
			First(&team, scopeId).Error; err != nil {
			return 0, err
		}
		return team.QuotaAllocated - team.QuotaGranted - team.QuotaUsed, nil
	case OrgQuotaPoolScopeDepartment:
		var department Department
		if err := DB.Select("id", "quota_budget", "quota_allocated", "quota_used").
			First(&department, scopeId).Error; err != nil {
			return 0, err
		}
		return department.QuotaBudget - department.QuotaAllocated - department.QuotaUsed, nil
	default:
		return 0, errors.New("unknown org quota pool scope: " + scope)
	}
}
