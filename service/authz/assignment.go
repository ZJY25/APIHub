package authz

import (
	"fmt"
	"strconv"
	"sync"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

var (
	authzDB           *gorm.DB
	roleAssignmentsMu sync.RWMutex
	roleAssignments   = map[int][]string{}
	orgProfiles       = map[int]orgProfile{}
	// orgUnitVersions holds the policy version of every department, team and
	// project so the policy gate can compare key snapshots without a query.
	orgUnitVersions = map[string]int64{}
)

type orgProfile struct {
	Level        string
	DepartmentId int
	TeamId       int
}

func orgUnitVersionKey(kind string, id int) string {
	return kind + ":" + strconv.Itoa(id)
}

// loadRoleAssignments refreshes the in-memory user -> role bindings. The
// enforcer keeps a snapshot so permission checks stay off the database; the
// periodic policy sync reloads the same snapshot on every instance.
func loadRoleAssignments(db *gorm.DB) error {
	var rows []model.UserRole
	if err := db.Order("user_id asc, role_key asc").Find(&rows).Error; err != nil {
		return err
	}
	next := make(map[int][]string, len(rows))
	for _, row := range rows {
		next[row.UserId] = append(next[row.UserId], row.RoleKey)
	}
	profiles := map[int]orgProfile{}
	if db.Migrator().HasTable(&model.User{}) {
		var users []model.User
		if err := db.Select("id", "org_level", "department_id", "team_id").Find(&users).Error; err == nil {
			for _, user := range users {
				if user.OrgLevel == "" && user.DepartmentId == 0 && user.TeamId == 0 {
					continue
				}
				profiles[user.Id] = orgProfile{
					Level:        user.OrgLevel,
					DepartmentId: user.DepartmentId,
					TeamId:       user.TeamId,
				}
			}
		}
	}
	versions := map[string]int64{}
	if db.Migrator().HasTable(&model.Department{}) {
		var rows []struct {
			Id            int
			PolicyVersion int
		}
		if err := db.Model(&model.Department{}).Select("id", "policy_version").Scan(&rows).Error; err == nil {
			for _, row := range rows {
				versions[orgUnitVersionKey("department", row.Id)] = int64(row.PolicyVersion)
			}
		}
	}
	if db.Migrator().HasTable(&model.Team{}) {
		var rows []struct {
			Id            int
			PolicyVersion int
		}
		if err := db.Model(&model.Team{}).Select("id", "policy_version").Scan(&rows).Error; err == nil {
			for _, row := range rows {
				versions[orgUnitVersionKey("team", row.Id)] = int64(row.PolicyVersion)
			}
		}
	}
	if db.Migrator().HasTable(&model.Project{}) {
		var rows []struct {
			Id            int
			PolicyVersion int
		}
		if err := db.Model(&model.Project{}).Select("id", "policy_version").Scan(&rows).Error; err == nil {
			for _, row := range rows {
				versions[orgUnitVersionKey("project", row.Id)] = int64(row.PolicyVersion)
			}
		}
	}
	roleAssignmentsMu.Lock()
	roleAssignments = next
	orgProfiles = profiles
	orgUnitVersions = versions
	roleAssignmentsMu.Unlock()
	return nil
}

// resolveSubjectRoles returns the role keys assigned to a subject. Explicit
// bindings win, then the organization level on the user, then the caller's
// platform identity (users.role), which is independent of the organization.
var resolveSubjectRoles = func(userID int, platformRole int) []string {
	roleAssignmentsMu.RLock()
	assigned := roleAssignments[userID]
	profile := orgProfiles[userID]
	roleAssignmentsMu.RUnlock()
	if len(assigned) > 0 {
		return append([]string(nil), assigned...)
	}
	switch {
	case platformRole >= common.RoleRootUser:
		return []string{BuiltInRoleRoot}
	case profile.Level == BuiltInRoleDeptManager:
		return []string{BuiltInRoleDeptManager}
	case profile.Level == BuiltInRoleTeamLead:
		return []string{BuiltInRoleTeamLead}
	case platformRole >= common.RoleAdminUser:
		return []string{BuiltInRolePlatformAdmin}
	default:
		return []string{BuiltInRoleMember}
	}
}

// RefreshRoleState reloads user role bindings and organization profiles after
// an administrative change, so the next permission check sees the new state.
func RefreshRoleState() error {
	if authzDB == nil {
		return fmt.Errorf("authz database is not initialized")
	}
	return loadRoleAssignments(authzDB)
}

// UserRoles returns the explicit role bindings of a user.
func UserRoles(userID int) ([]string, error) {
	if authzDB == nil {
		return nil, fmt.Errorf("authz database is not initialized")
	}
	var rows []model.UserRole
	if err := authzDB.Where("user_id = ?", userID).Order("role_key asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	roles := make([]string, 0, len(rows))
	for _, row := range rows {
		roles = append(roles, row.RoleKey)
	}
	return roles, nil
}

// SetUserRoles replaces every explicit role binding of a user. Unknown role
// keys are rejected so a typo cannot silently grant nothing.
func SetUserRoles(userID int, roleKeys []string) error {
	if authzDB == nil {
		return fmt.Errorf("authz database is not initialized")
	}
	for _, roleKey := range roleKeys {
		if _, ok := roleSpec(roleKey); !ok {
			return fmt.Errorf("unknown authorization role %q", roleKey)
		}
	}
	return authzDB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&model.UserRole{}).Error; err != nil {
			return err
		}
		if len(roleKeys) == 0 {
			return nil
		}
		rows := make([]model.UserRole, 0, len(roleKeys))
		for _, roleKey := range roleKeys {
			rows = append(rows, model.UserRole{UserId: userID, RoleKey: roleKey})
		}
		if err := tx.Create(&rows).Error; err != nil {
			return err
		}
		return loadRoleAssignments(tx)
	})
}

// managedRoleKey is the role whose baseline per-user overrides are expressed
// relative to. It is the highest non-superuser role.
const managedRoleKey = BuiltInRoleOps
