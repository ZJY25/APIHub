package authz

import (
	"slices"

	"gorm.io/gorm"
)

// ScopeKind is how much of the organization a subject may read.
type ScopeKind int

const (
	// ScopeSelf limits the subject to their own records.
	ScopeSelf ScopeKind = iota
	// ScopeTeam limits the subject to the members of their team.
	ScopeTeam
	// ScopeDepartment limits the subject to the members of their department.
	ScopeDepartment
	// ScopeAll removes the scope restriction.
	ScopeAll
)

// DataScope describes the row filter a subject may read.
type DataScope struct {
	Kind         ScopeKind
	UserID       int
	DepartmentId int
	TeamId       int
}

// ScopeFor derives the data scope from the subject's roles and organization
// profile. Platform-level identities read everything; managers read the subtree
// of the position recorded on their user profile. Explicit RBAC bindings do not
// widen or narrow the organizational scope.
func ScopeFor(userID int, platformRole int) DataScope {
	roles := resolveSubjectRoles(userID, platformRole)
	if slices.ContainsFunc(roles, isSuperuserRole) || slices.Contains(roles, BuiltInRoleAuditor) {
		return DataScope{Kind: ScopeAll, UserID: userID}
	}
	return OrgScopeFor(userID)
}

// OrgScopeFor derives the data scope solely from the user's organization
// placement. Quota authority follows the position in the organization chart,
// so explicit RBAC bindings must not widen or narrow it.
func OrgScopeFor(userID int) DataScope {
	roleAssignmentsMu.RLock()
	profile := orgProfiles[userID]
	roleAssignmentsMu.RUnlock()
	switch {
	case profile.Level == BuiltInRoleDeptManager && profile.DepartmentId > 0:
		return DataScope{Kind: ScopeDepartment, UserID: userID, DepartmentId: profile.DepartmentId}
	case profile.Level == BuiltInRoleTeamLead && profile.TeamId > 0:
		return DataScope{Kind: ScopeTeam, UserID: userID, TeamId: profile.TeamId}
	default:
		return DataScope{Kind: ScopeSelf, UserID: userID}
	}
}

// Apply restricts a query by the given user-id column. The department and team
// filters resolve member ids against the primary users table, so they also work
// when logs live in a separate database.
func (s DataScope) Apply(db *gorm.DB, column string) *gorm.DB {
	switch s.Kind {
	case ScopeAll:
		return db
	case ScopeDepartment:
		if s.DepartmentId <= 0 {
			return db.Where("1 = 0")
		}
		return db.Where(column+" IN (?)", s.memberIDs(db, "department_id", s.DepartmentId))
	case ScopeTeam:
		if s.TeamId <= 0 {
			return db.Where("1 = 0")
		}
		return db.Where(column+" IN (?)", s.memberIDs(db, "team_id", s.TeamId))
	default:
		return db.Where(column+" = ?", s.UserID)
	}
}

func (s DataScope) memberIDs(db *gorm.DB, column string, value int) *gorm.DB {
	return db.Session(&gorm.Session{NewDB: true}).
		Table("users").
		Select("id").
		Where(column+" = ?", value)
}

// UserIDs resolves the visible user ids for a restricted scope. The boolean is
// false when the scope has no user restriction. Manager scopes resolve member
// ids from the primary database so the result can also filter a log database.
func (s DataScope) UserIDs() ([]int, bool) {
	switch s.Kind {
	case ScopeAll:
		return nil, false
	case ScopeSelf:
		return []int{s.UserID}, true
	}
	if authzDB == nil {
		return []int{}, true
	}
	column, value := "department_id", s.DepartmentId
	if s.Kind == ScopeTeam {
		column, value = "team_id", s.TeamId
	}
	if value <= 0 {
		return []int{}, true
	}
	ids := make([]int, 0)
	if err := authzDB.Table("users").Where(column+" = ?", value).Pluck("id", &ids).Error; err != nil {
		return []int{}, true
	}
	return ids, true
}
