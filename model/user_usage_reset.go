package model

import (
	"gorm.io/gorm"
)

// UsageResetSnapshot records a user's accumulated usage before it is cleared,
// so callers can write an audit entry for the reset.
type UsageResetSnapshot struct {
	UserId    int
	Username  string
	UsedQuota int
}

type UsageResetResult struct {
	Users []UsageResetSnapshot
}

// ResetUserUsage clears the accumulated usage counter for the given users.
// When a user spends from an inherited department/team pool, the usage that
// user contributed to that shared pool is also released, so a later allocation
// is not reduced by usage that has already been cleared. Consumption logs are
// untouched, so users can still review their history.
func ResetUserUsage(userIds []int) (UsageResetResult, error) {
	result := UsageResetResult{}
	ids := make([]int, 0, len(userIds))
	seen := make(map[int]struct{}, len(userIds))
	for _, userId := range userIds {
		if userId <= 0 {
			continue
		}
		if _, ok := seen[userId]; ok {
			continue
		}
		seen[userId] = struct{}{}
		ids = append(ids, userId)
	}
	if len(ids) == 0 {
		return result, nil
	}

	DiscardPendingUsedQuota(ids)

	err := DB.Transaction(func(tx *gorm.DB) error {
		var users []User
		if err := lockForUpdate(tx).
			Select("id", "username", "used_quota", "department_id", "team_id", "allocation_mode").
			Where("id IN ?", ids).
			Order("id").
			Find(&users).Error; err != nil {
			return err
		}
		if len(users) == 0 {
			return nil
		}

		result.Users = make([]UsageResetSnapshot, 0, len(users))
		effectiveIds := make([]int, 0, len(users))
		teamIds := make([]int, 0, len(users))
		departmentIds := make([]int, 0, len(users))
		for _, user := range users {
			result.Users = append(result.Users, UsageResetSnapshot{
				UserId:    user.Id,
				Username:  user.Username,
				UsedQuota: user.UsedQuota,
			})
			effectiveIds = append(effectiveIds, user.Id)
			if user.TeamId > 0 {
				teamIds = append(teamIds, user.TeamId)
			}
			if user.DepartmentId > 0 {
				departmentIds = append(departmentIds, user.DepartmentId)
			}
		}

		teams := make(map[int]Team, len(teamIds))
		if len(teamIds) > 0 {
			var rows []Team
			if err := tx.Select("id", "allocation_mode", "quota_allocated").
				Where("id IN ?", teamIds).Find(&rows).Error; err != nil {
				return err
			}
			for _, team := range rows {
				teams[int(team.Id)] = team
			}
		}
		departments := make(map[int]Department, len(departmentIds))
		if len(departmentIds) > 0 {
			var rows []Department
			if err := tx.Select("id", "quota_budget").
				Where("id IN ?", departmentIds).Find(&rows).Error; err != nil {
				return err
			}
			for _, department := range rows {
				departments[int(department.Id)] = department
			}
		}

		teamUsage := make(map[int]int64)
		departmentUsage := make(map[int]int64)
		for _, user := range users {
			if user.UsedQuota <= 0 || NormalizeAllocationMode(user.AllocationMode) != AllocationModeInherit {
				continue
			}
			scope, scopeId := resolveUsageResetPool(user, teams, departments)
			switch scope {
			case OrgQuotaPoolScopeTeam:
				teamUsage[scopeId] += int64(user.UsedQuota)
			case OrgQuotaPoolScopeDepartment:
				departmentUsage[scopeId] += int64(user.UsedQuota)
			}
		}

		if err := tx.Model(&User{}).Where("id IN ?", effectiveIds).
			UpdateColumn("used_quota", 0).Error; err != nil {
			return err
		}
		for teamId, used := range teamUsage {
			if err := tx.Model(&Team{}).Where("id = ?", teamId).
				UpdateColumn("quota_used", gorm.Expr("CASE WHEN quota_used < ? THEN 0 ELSE quota_used - ? END", used, used)).
				Error; err != nil {
				return err
			}
		}
		for departmentId, used := range departmentUsage {
			if err := tx.Model(&Department{}).Where("id = ?", departmentId).
				UpdateColumn("quota_used", gorm.Expr("CASE WHEN quota_used < ? THEN 0 ELSE quota_used - ? END", used, used)).
				Error; err != nil {
				return err
			}
		}
		return nil
	})
	return result, err
}

// ResetAllUserUsage clears accumulated usage for every user and every shared
// department/team pool. Consumption logs are kept.
func ResetAllUserUsage() (int64, error) {
	DiscardAllPendingUsedQuota()
	var affectedUserCount int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&User{}).Where("used_quota <> 0").UpdateColumn("used_quota", 0)
		if result.Error != nil {
			return result.Error
		}
		affectedUserCount = result.RowsAffected
		if err := tx.Model(&Team{}).Where("quota_used <> 0").
			UpdateColumn("quota_used", 0).Error; err != nil {
			return err
		}
		return tx.Model(&Department{}).Where("quota_used <> 0").
			UpdateColumn("quota_used", 0).Error
	})
	return affectedUserCount, err
}

func resolveUsageResetPool(user User, teams map[int]Team, departments map[int]Department) (string, int) {
	if user.TeamId > 0 {
		team, ok := teams[user.TeamId]
		if !ok {
			return "", 0
		}
		if NormalizeAllocationMode(team.AllocationMode) != AllocationModeInherit {
			if team.QuotaAllocated <= 0 {
				return "", 0
			}
			return OrgQuotaPoolScopeTeam, int(team.Id)
		}
	}
	if user.DepartmentId <= 0 {
		return "", 0
	}
	department, ok := departments[user.DepartmentId]
	if !ok || department.QuotaBudget <= 0 {
		return "", 0
	}
	return OrgQuotaPoolScopeDepartment, int(department.Id)
}
