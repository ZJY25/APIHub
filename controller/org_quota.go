package controller

import (
	"errors"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service/authz"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	manageAuditActionQuotaBudget   = "quota.budget"
	manageAuditActionQuotaAllocate = "quota.allocate"
	manageAuditActionQuotaRevoke   = "quota.revoke"
	manageAuditActionQuotaMode     = "quota.mode"
)

type quotaMemberResponse struct {
	Id             int    `json:"id,string"`
	Username       string `json:"username"`
	DisplayName    string `json:"display_name"`
	Quota          int    `json:"quota"`
	UsedQuota      int    `json:"used_quota"`
	OrgLevel       string `json:"org_level"`
	AllocationMode string `json:"allocation_mode"`
	// PoolScope and PoolName identify where an inheriting member spends from.
	// They stay empty for fixed members.
	PoolScope string `json:"pool_scope,omitempty"`
	PoolName  string `json:"pool_name,omitempty"`
	// PoolAvailable is the remaining quota of that pool right now.
	PoolAvailable int64 `json:"pool_available"`
}

type quotaTeamResponse struct {
	model.Team
	QuotaRemaining   int64                 `json:"quota_remaining"`
	CanManageMembers bool                  `json:"can_manage_members"`
	Members          []quotaMemberResponse `json:"members"`
}

type quotaDepartmentResponse struct {
	model.Department
	QuotaRemaining int64               `json:"quota_remaining"`
	QuotaVisible   bool                `json:"quota_visible"`
	CanSetBudget   bool                `json:"can_set_budget"`
	CanManageTeams bool                `json:"can_manage_teams"`
	Teams          []quotaTeamResponse `json:"teams"`
	// UnassignedMembers are department members without a team. They spend
	// directly from the department pool, so the console shows them inside the
	// department block.
	UnassignedMembers   []quotaMemberResponse `json:"unassigned_members"`
	CanManageUnassigned bool                  `json:"can_manage_unassigned"`
}

type quotaActor struct {
	role  int
	scope authz.DataScope
}

func newQuotaActor(c *gin.Context) quotaActor {
	userID := c.GetInt("id")
	role := c.GetInt("role")
	scope := authz.OrgScopeFor(userID)
	if role >= common.RoleAdminUser {
		scope = authz.DataScope{Kind: authz.ScopeAll, UserID: userID}
	}
	return quotaActor{role: role, scope: scope}
}

func (a quotaActor) isSuperuser() bool {
	return a.role >= common.RoleAdminUser
}

// isRoot reports whether the actor is the built-in super administrator, who
// outranks the organization chart and may allocate quota at every level.
func (a quotaActor) isRoot() bool {
	return a.role >= common.RoleRootUser
}

// enabledLeaderExists reports whether the unit still has an enabled user in
// the given organization level. Disabled, deleted or moved users do not count.
func enabledLeaderExists(column string, unitID int, level string) (bool, error) {
	var count int64
	err := model.DB.Model(&model.User{}).
		Where(column+" = ? AND org_level = ? AND status = ?", unitID, level, common.UserStatusEnabled).
		Count(&count).Error
	return count > 0, err
}

// canManageDepartment reports whether the actor may move quota between a
// department and its teams or projects. The root super administrator may always
// do so; department managers always qualify for their own department; other
// superusers only step in when the department has no enabled manager.
func (a quotaActor) canManageDepartment(departmentID int) (bool, error) {
	if a.isRoot() {
		return true, nil
	}
	if a.scope.Kind == authz.ScopeDepartment && a.scope.DepartmentId == departmentID {
		return true, nil
	}
	if !a.isSuperuser() {
		return false, nil
	}
	hasManager, err := enabledLeaderExists("department_id", departmentID, authz.BuiltInRoleDeptManager)
	if err != nil {
		return false, err
	}
	return !hasManager, nil
}

// canManageTeamMembers reports whether the actor may grant or revoke member
// quota inside a team. The root super administrator may always do so; the team
// lead always qualifies for their own team; a department manager takes over only
// when the team has no enabled lead, and other superusers only when both the
// team lead and the department manager are missing.
func (a quotaActor) canManageTeamMembers(departmentID, teamID int, hasLead bool, hasManager bool) bool {
	if a.isRoot() {
		return true
	}
	if a.scope.Kind == authz.ScopeTeam && a.scope.TeamId == teamID {
		return true
	}
	if hasLead {
		return false
	}
	if a.scope.Kind == authz.ScopeDepartment && a.scope.DepartmentId == departmentID {
		return true
	}
	return a.isSuperuser() && !hasManager
}

func (a quotaActor) canManageMembers(departmentID, teamID int) (bool, error) {
	hasLead, err := enabledLeaderExists("team_id", teamID, authz.BuiltInRoleTeamLead)
	if err != nil {
		return false, err
	}
	hasManager, err := enabledLeaderExists("department_id", departmentID, authz.BuiltInRoleDeptManager)
	if err != nil {
		return false, err
	}
	return a.canManageTeamMembers(departmentID, teamID, hasLead, hasManager), nil
}

func quotaLeaderPresence() (map[int]bool, map[int]bool, error) {
	var users []model.User
	err := model.DB.Select("department_id", "team_id", "org_level").
		Where("org_level IN ? AND status = ?",
			[]string{authz.BuiltInRoleDeptManager, authz.BuiltInRoleTeamLead},
			common.UserStatusEnabled).
		Find(&users).Error
	if err != nil {
		return nil, nil, err
	}
	managers := make(map[int]bool)
	leads := make(map[int]bool)
	for _, user := range users {
		switch user.OrgLevel {
		case authz.BuiltInRoleDeptManager:
			if user.DepartmentId > 0 {
				managers[user.DepartmentId] = true
			}
		case authz.BuiltInRoleTeamLead:
			if user.TeamId > 0 {
				leads[user.TeamId] = true
			}
		}
	}
	return managers, leads, nil
}

// GetQuotaAllocationOverview returns the department → team → member hierarchy
// with the remaining quota of every level, limited to the requester's scope.
func GetQuotaAllocationOverview(c *gin.Context) {
	actor := newQuotaActor(c)
	scope := actor.scope
	if scope.Kind == authz.ScopeSelf {
		common.ApiSuccess(c, []quotaDepartmentResponse{})
		return
	}
	managersByDepartment, leadsByTeam, err := quotaLeaderPresence()
	if err != nil {
		common.ApiError(c, err)
		return
	}

	departmentQuery := model.DB.Model(&model.Department{}).Order("name asc")
	switch scope.Kind {
	case authz.ScopeDepartment:
		departmentQuery = departmentQuery.Where("id = ?", scope.DepartmentId)
	case authz.ScopeTeam:
		var team model.Team
		if err := model.DB.Select("department_id").First(&team, scope.TeamId).Error; err != nil {
			common.ApiError(c, err)
			return
		}
		departmentQuery = departmentQuery.Where("id = ?", team.DepartmentId)
	}
	var departments []model.Department
	if err := departmentQuery.Find(&departments).Error; err != nil {
		common.ApiError(c, err)
		return
	}

	departmentIDs := make([]int, 0, len(departments))
	departmentNames := make(map[int]string, len(departments))
	departmentPoolAvailable := make(map[int]int64, len(departments))
	for _, department := range departments {
		departmentIDs = append(departmentIDs, int(department.Id))
		departmentNames[int(department.Id)] = department.Name
		departmentPoolAvailable[int(department.Id)] = department.QuotaBudget - department.QuotaAllocated - department.QuotaUsed
	}
	teamQuery := model.DB.Model(&model.Team{}).Order("name asc")
	if len(departmentIDs) == 0 {
		teamQuery = teamQuery.Where("1 = 0")
	} else {
		teamQuery = teamQuery.Where("department_id IN ?", departmentIDs)
	}
	if scope.Kind == authz.ScopeTeam {
		teamQuery = teamQuery.Where("id = ?", scope.TeamId)
	}
	var teams []model.Team
	if err := teamQuery.Find(&teams).Error; err != nil {
		common.ApiError(c, err)
		return
	}

	teamIDs := make([]int, 0, len(teams))
	for _, team := range teams {
		teamIDs = append(teamIDs, int(team.Id))
	}
	membersByTeam := make(map[int][]quotaMemberResponse, len(teams))
	if len(teamIDs) > 0 {
		var users []model.User
		if err := model.DB.Select("id", "username", "display_name", "quota", "used_quota", "org_level", "team_id", "allocation_mode").
			Where("team_id IN ?", teamIDs).Order("username asc").Find(&users).Error; err != nil {
			common.ApiError(c, err)
			return
		}
		for _, user := range users {
			membersByTeam[user.TeamId] = append(membersByTeam[user.TeamId], quotaMemberResponse{
				Id:             user.Id,
				Username:       user.Username,
				DisplayName:    user.DisplayName,
				Quota:          user.Quota,
				UsedQuota:      user.UsedQuota,
				OrgLevel:       user.OrgLevel,
				AllocationMode: model.NormalizeAllocationMode(user.AllocationMode),
			})
		}
	}

	// Department members without a team are managed from the department block.
	// A team-scoped manager never sees them.
	unassignedByDepartment := make(map[int][]quotaMemberResponse, len(departments))
	if scope.Kind != authz.ScopeTeam && len(departmentIDs) > 0 {
		var users []model.User
		if err := model.DB.Select("id", "username", "display_name", "quota", "used_quota", "org_level", "department_id", "allocation_mode").
			Where("team_id = 0 AND department_id IN ?", departmentIDs).Order("username asc").Find(&users).Error; err != nil {
			common.ApiError(c, err)
			return
		}
		for _, user := range users {
			member := quotaMemberResponse{
				Id:             user.Id,
				Username:       user.Username,
				DisplayName:    user.DisplayName,
				Quota:          user.Quota,
				UsedQuota:      user.UsedQuota,
				OrgLevel:       user.OrgLevel,
				AllocationMode: model.NormalizeAllocationMode(user.AllocationMode),
			}
			if member.AllocationMode == model.AllocationModeInherit {
				member.PoolScope = model.OrgQuotaPoolScopeDepartment
				member.PoolName = departmentNames[user.DepartmentId]
				member.PoolAvailable = departmentPoolAvailable[user.DepartmentId]
			}
			unassignedByDepartment[user.DepartmentId] = append(unassignedByDepartment[user.DepartmentId], member)
		}
	}

	teamsByDepartment := make(map[int][]quotaTeamResponse, len(departments))
	for _, team := range teams {
		members := membersByTeam[int(team.Id)]
		if members == nil {
			members = []quotaMemberResponse{}
		}
		// Members of a team spend from that team while it holds an allocation;
		// once it inherits, the pool is the department above it.
		poolScope := model.OrgQuotaPoolScopeTeam
		poolName := team.Name
		poolAvailable := team.QuotaAllocated - team.QuotaGranted - team.QuotaUsed
		if model.NormalizeAllocationMode(team.AllocationMode) == model.AllocationModeInherit {
			poolScope = model.OrgQuotaPoolScopeDepartment
			poolName = departmentNames[team.DepartmentId]
			poolAvailable = departmentPoolAvailable[team.DepartmentId]
		}
		for i := range members {
			if members[i].AllocationMode != model.AllocationModeInherit {
				continue
			}
			members[i].PoolScope = poolScope
			members[i].PoolName = poolName
			members[i].PoolAvailable = poolAvailable
		}
		teamsByDepartment[team.DepartmentId] = append(teamsByDepartment[team.DepartmentId], quotaTeamResponse{
			Team:             team,
			QuotaRemaining:   poolAvailable,
			CanManageMembers: actor.canManageTeamMembers(team.DepartmentId, int(team.Id), leadsByTeam[int(team.Id)], managersByDepartment[team.DepartmentId]),
			Members:          members,
		})
	}

	result := make([]quotaDepartmentResponse, 0, len(departments))
	for _, department := range departments {
		departmentTeams := teamsByDepartment[int(department.Id)]
		if departmentTeams == nil {
			departmentTeams = []quotaTeamResponse{}
		}
		departmentMembers := unassignedByDepartment[int(department.Id)]
		if departmentMembers == nil {
			departmentMembers = []quotaMemberResponse{}
		}
		canManageDepartment := actor.isRoot() ||
			(scope.Kind == authz.ScopeDepartment && scope.DepartmentId == int(department.Id)) ||
			(actor.isSuperuser() && !managersByDepartment[int(department.Id)])
		quotaVisible := scope.Kind != authz.ScopeTeam
		departmentForResponse := department
		quotaRemaining := departmentPoolAvailable[int(department.Id)]
		if !quotaVisible {
			departmentForResponse.QuotaBudget = 0
			departmentForResponse.QuotaAllocated = 0
			departmentForResponse.QuotaUsed = 0
			quotaRemaining = 0
		}
		result = append(result, quotaDepartmentResponse{
			Department:          departmentForResponse,
			QuotaRemaining:      quotaRemaining,
			QuotaVisible:        quotaVisible,
			CanSetBudget:        actor.isSuperuser(),
			CanManageTeams:      canManageDepartment,
			Teams:               departmentTeams,
			UnassignedMembers:   departmentMembers,
			CanManageUnassigned: quotaVisible && canManageDepartment,
		})
	}
	common.ApiSuccess(c, result)
}

// SetDepartmentBudget sets the total quota budget of a department. The route
// is restricted to superusers; department managers cannot raise their own
// budget.
func SetDepartmentBudget(c *gin.Context) {
	departmentID, err := strconv.Atoi(c.Param("id"))
	if err != nil || departmentID <= 0 {
		common.ApiErrorMsg(c, "invalid department")
		return
	}
	var req struct {
		Budget int64  `json:"budget"`
		Remark string `json:"remark"`
		// All asks the server to zero the remaining quota by setting the budget
		// to the exact allocated-plus-consumed amount under the row lock.
		All bool `json:"all"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (!req.All && req.Budget < 0) {
		common.ApiErrorMsg(c, "invalid quota budget")
		return
	}
	operatorID := c.GetInt("id")
	var applied int64
	if req.All {
		applied, err = model.SetDepartmentBudgetAll(departmentID, operatorID, req.Remark)
	} else {
		applied = req.Budget
		err = model.SetDepartmentBudget(departmentID, req.Budget, operatorID, req.Remark)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionQuotaBudget, map[string]any{
		"department_id": departmentID,
		"budget":        applied,
	})
	common.ApiSuccess(c, nil)
}

// AllocateTeamQuota moves quota from a department budget to one of its teams.
func AllocateTeamQuota(c *gin.Context) {
	teamID, err := strconv.Atoi(c.Param("id"))
	if err != nil || teamID <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	var req struct {
		Amount int64  `json:"amount"`
		Remark string `json:"remark"`
		// All allocates the department's exact remaining quota under the lock.
		All bool `json:"all"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (!req.All && req.Amount <= 0) {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	var team model.Team
	if err := model.DB.Select("id", "department_id").First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "team not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	actor := newQuotaActor(c)
	allowed, err := actor.canManageDepartment(team.DepartmentId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !allowed {
		common.ApiErrorMsg(c, "no permission to allocate quota for this team")
		return
	}
	operatorID := c.GetInt("id")
	applied := req.Amount
	if req.All {
		applied, err = model.AllocateTeamQuotaAll(team.DepartmentId, teamID, operatorID, req.Remark)
	} else {
		err = model.AllocateTeamQuota(team.DepartmentId, teamID, req.Amount, operatorID, req.Remark)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionQuotaAllocate, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"amount":        applied,
	})
	common.ApiSuccess(c, nil)
}

// GrantMemberQuota moves quota from a team allocation to one of its members.
func GrantMemberQuota(c *gin.Context) {
	teamID, err := strconv.Atoi(c.Param("id"))
	if err != nil || teamID <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	userID, err := strconv.Atoi(c.Param("userId"))
	if err != nil || userID <= 0 {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	var req struct {
		Amount int64  `json:"amount"`
		Remark string `json:"remark"`
		// All grants the team's exact remaining quota under the lock.
		All bool `json:"all"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (!req.All && req.Amount <= 0) {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	var team model.Team
	if err := model.DB.Select("id", "department_id").First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "team not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	actor := newQuotaActor(c)
	allowed, err := actor.canManageMembers(team.DepartmentId, teamID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !allowed {
		common.ApiErrorMsg(c, "no permission to grant quota for this team")
		return
	}
	operatorID := c.GetInt("id")
	applied := req.Amount
	if req.All {
		applied, err = model.GrantMemberQuotaAll(teamID, userID, operatorID, req.Remark)
	} else {
		err = model.GrantMemberQuota(teamID, userID, req.Amount, operatorID, req.Remark)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(
		"Quota allocated to member {{quota}}",
		map[string]any{"quota": logger.FormatQuota(int(applied))},
	))
	recordManageAudit(c, manageAuditActionQuotaAllocate, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"user_id":       strconv.Itoa(userID),
		"amount":        applied,
	})
	common.ApiSuccess(c, nil)
}

// RevokeTeamQuota returns quota from a team to its department.
func RevokeTeamQuota(c *gin.Context) {
	teamID, err := strconv.Atoi(c.Param("id"))
	if err != nil || teamID <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	var req struct {
		Amount int64  `json:"amount"`
		Remark string `json:"remark"`
		// All revokes the team's exact remaining quota under the lock.
		All bool `json:"all"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (!req.All && req.Amount <= 0) {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	var team model.Team
	if err := model.DB.Select("id", "department_id").First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "team not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	actor := newQuotaActor(c)
	allowed, err := actor.canManageDepartment(team.DepartmentId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !allowed {
		common.ApiErrorMsg(c, "no permission to revoke quota for this team")
		return
	}
	operatorID := c.GetInt("id")
	applied := req.Amount
	if req.All {
		applied, err = model.RevokeTeamQuotaAll(team.DepartmentId, teamID, operatorID, req.Remark)
	} else {
		err = model.RevokeTeamQuota(team.DepartmentId, teamID, req.Amount, operatorID, req.Remark)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionQuotaRevoke, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"amount":        applied,
	})
	common.ApiSuccess(c, nil)
}

// RevokeMemberQuota moves quota from a member wallet back to the team.
func RevokeMemberQuota(c *gin.Context) {
	teamID, err := strconv.Atoi(c.Param("id"))
	if err != nil || teamID <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	userID, err := strconv.Atoi(c.Param("userId"))
	if err != nil || userID <= 0 {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	var req struct {
		Amount int64  `json:"amount"`
		Remark string `json:"remark"`
		// All revokes the member's exact wallet balance under the lock.
		All bool `json:"all"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (!req.All && req.Amount <= 0) {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	var team model.Team
	if err := model.DB.Select("id", "department_id").First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "team not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	actor := newQuotaActor(c)
	allowed, err := actor.canManageMembers(team.DepartmentId, teamID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !allowed {
		common.ApiErrorMsg(c, "no permission to revoke quota for this team")
		return
	}
	operatorID := c.GetInt("id")
	applied := req.Amount
	if req.All {
		applied, err = model.RevokeMemberQuotaAll(teamID, userID, operatorID, req.Remark)
	} else {
		err = model.RevokeMemberQuota(teamID, userID, req.Amount, operatorID, req.Remark)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(
		"Quota revoked from member {{quota}}",
		map[string]any{"quota": logger.FormatQuota(int(applied))},
	))
	recordManageAudit(c, manageAuditActionQuotaRevoke, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"user_id":       strconv.Itoa(userID),
		"amount":        applied,
	})
	common.ApiSuccess(c, nil)
}

// parseQuotaUserIDs turns the selected member IDs into positive integers and
// drops duplicates, rejecting anything that is not a valid ID.
func parseQuotaUserIDs(raw []string) ([]int, bool) {
	seen := make(map[int]struct{}, len(raw))
	userIDs := make([]int, 0, len(raw))
	for _, value := range raw {
		userID, err := strconv.Atoi(value)
		if err != nil || userID <= 0 {
			return nil, false
		}
		if _, ok := seen[userID]; ok {
			continue
		}
		seen[userID] = struct{}{}
		userIDs = append(userIDs, userID)
	}
	return userIDs, true
}

// GrantMemberQuotaBatch grants the same amount to every selected member at once.
func GrantMemberQuotaBatch(c *gin.Context) {
	teamID, err := strconv.Atoi(c.Param("id"))
	if err != nil || teamID <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	var req struct {
		UserIDs []string `json:"user_ids"`
		Amount  int64    `json:"amount"`
		Remark  string   `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Amount <= 0 {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	userIDs, ok := parseQuotaUserIDs(req.UserIDs)
	if !ok {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	var team model.Team
	if err := model.DB.Select("id", "department_id").First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "team not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	actor := newQuotaActor(c)
	allowed, err := actor.canManageMembers(team.DepartmentId, teamID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !allowed {
		common.ApiErrorMsg(c, "no permission to grant quota for this team")
		return
	}
	applied, err := model.GrantMemberQuotaBatch(teamID, userIDs, req.Amount, c.GetInt("id"), req.Remark)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	for _, userID := range userIDs {
		model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(
			"Quota allocated to member {{quota}}",
			map[string]any{"quota": logger.FormatQuota(int(req.Amount))},
		))
	}
	recordManageAudit(c, manageAuditActionQuotaAllocate, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"user_ids":      userIDs,
		"amount":        applied,
	})
	common.ApiSuccess(c, nil)
}

// RevokeMemberQuotaBatch moves the same amount back from every selected member.
func RevokeMemberQuotaBatch(c *gin.Context) {
	teamID, err := strconv.Atoi(c.Param("id"))
	if err != nil || teamID <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	var req struct {
		UserIDs []string `json:"user_ids"`
		Amount  int64    `json:"amount"`
		Remark  string   `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Amount <= 0 {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	userIDs, ok := parseQuotaUserIDs(req.UserIDs)
	if !ok {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	var team model.Team
	if err := model.DB.Select("id", "department_id").First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "team not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	actor := newQuotaActor(c)
	allowed, err := actor.canManageMembers(team.DepartmentId, teamID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !allowed {
		common.ApiErrorMsg(c, "no permission to revoke quota for this team")
		return
	}
	applied, err := model.RevokeMemberQuotaBatch(teamID, userIDs, req.Amount, c.GetInt("id"), req.Remark)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	for _, userID := range userIDs {
		model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(
			"Quota revoked from member {{quota}}",
			map[string]any{"quota": logger.FormatQuota(int(req.Amount))},
		))
	}
	recordManageAudit(c, manageAuditActionQuotaRevoke, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"user_ids":      userIDs,
		"amount":        applied,
	})
	common.ApiSuccess(c, nil)
}

// SetTeamAllocationMode switches a team between holding its own allocation and
// inheriting the department pool. A department manager makes this decision;
// switching to inherit returns the un-granted part of the allocation.
func SetTeamAllocationMode(c *gin.Context) {
	teamID, err := strconv.Atoi(c.Param("id"))
	if err != nil || teamID <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	var req struct {
		Mode string `json:"mode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "invalid allocation mode")
		return
	}
	if err := model.ValidateAllocationMode(req.Mode); err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	var team model.Team
	if err := model.DB.Select("id", "department_id").First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "team not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	actor := newQuotaActor(c)
	allowed, err := actor.canManageDepartment(team.DepartmentId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !allowed {
		common.ApiErrorMsg(c, "no permission to change the allocation mode of this team")
		return
	}
	if err := model.SetTeamAllocationMode(teamID, req.Mode, c.GetInt("id")); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionQuotaMode, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"mode":          req.Mode,
	})
	common.ApiSuccess(c, nil)
}

// SetMemberAllocationMode switches one member between a wallet funded by the
// team grant and the shared pool above it.
func SetMemberAllocationMode(c *gin.Context) {
	teamID, err := strconv.Atoi(c.Param("id"))
	if err != nil || teamID <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	userID, err := strconv.Atoi(c.Param("userId"))
	if err != nil || userID <= 0 {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	var req struct {
		Mode string `json:"mode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "invalid allocation mode")
		return
	}
	if err := model.ValidateAllocationMode(req.Mode); err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	var team model.Team
	if err := model.DB.Select("id", "department_id").First(&team, teamID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "team not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	actor := newQuotaActor(c)
	allowed, err := actor.canManageMembers(team.DepartmentId, teamID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !allowed {
		common.ApiErrorMsg(c, "no permission to change the allocation mode of this member")
		return
	}
	if err := model.SetMemberAllocationMode(teamID, userID, req.Mode, c.GetInt("id")); err != nil {
		common.ApiError(c, err)
		return
	}
	message := "Member switched to fixed allocation"
	if req.Mode == model.AllocationModeInherit {
		message = "Member switched to inherited quota"
	}
	model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(message))
	recordManageAudit(c, manageAuditActionQuotaMode, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"user_id":       strconv.Itoa(userID),
		"mode":          req.Mode,
	})
	common.ApiSuccess(c, nil)
}

// authorizeDepartmentQuota loads the department and checks that the actor may
// manage its quota. On failure it writes the response and returns false.
func authorizeDepartmentQuota(c *gin.Context, departmentID int) bool {
	var department model.Department
	if err := model.DB.Select("id").First(&department, departmentID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "department not found")
			return false
		}
		common.ApiError(c, err)
		return false
	}
	allowed, err := newQuotaActor(c).canManageDepartment(departmentID)
	if err != nil {
		common.ApiError(c, err)
		return false
	}
	if !allowed {
		common.ApiErrorMsg(c, "no permission to manage quota for this department")
		return false
	}
	return true
}

// GrantDepartmentMemberQuota moves quota from the department pool to a member
// who does not belong to any team.
func GrantDepartmentMemberQuota(c *gin.Context) {
	departmentID, err := strconv.Atoi(c.Param("id"))
	if err != nil || departmentID <= 0 {
		common.ApiErrorMsg(c, "invalid department")
		return
	}
	userID, err := strconv.Atoi(c.Param("userId"))
	if err != nil || userID <= 0 {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	var req struct {
		Amount int64  `json:"amount"`
		Remark string `json:"remark"`
		// All grants the department's exact remaining quota under the lock.
		All bool `json:"all"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (!req.All && req.Amount <= 0) {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	if !authorizeDepartmentQuota(c, departmentID) {
		return
	}
	operatorID := c.GetInt("id")
	applied := req.Amount
	if req.All {
		applied, err = model.GrantDepartmentMemberQuotaAll(departmentID, userID, operatorID, req.Remark)
	} else {
		err = model.GrantDepartmentMemberQuota(departmentID, userID, req.Amount, operatorID, req.Remark)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(
		"Quota allocated to member {{quota}}",
		map[string]any{"quota": logger.FormatQuota(int(applied))},
	))
	recordManageAudit(c, manageAuditActionQuotaAllocate, map[string]any{
		"department_id": departmentID,
		"user_id":       strconv.Itoa(userID),
		"amount":        applied,
	})
	common.ApiSuccess(c, nil)
}

// RevokeDepartmentMemberQuota moves quota from a member wallet back to the
// department pool.
func RevokeDepartmentMemberQuota(c *gin.Context) {
	departmentID, err := strconv.Atoi(c.Param("id"))
	if err != nil || departmentID <= 0 {
		common.ApiErrorMsg(c, "invalid department")
		return
	}
	userID, err := strconv.Atoi(c.Param("userId"))
	if err != nil || userID <= 0 {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	var req struct {
		Amount int64  `json:"amount"`
		Remark string `json:"remark"`
		// All revokes the member's exact wallet balance under the lock.
		All bool `json:"all"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (!req.All && req.Amount <= 0) {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	if !authorizeDepartmentQuota(c, departmentID) {
		return
	}
	operatorID := c.GetInt("id")
	applied := req.Amount
	if req.All {
		applied, err = model.RevokeDepartmentMemberQuotaAll(departmentID, userID, operatorID, req.Remark)
	} else {
		err = model.RevokeDepartmentMemberQuota(departmentID, userID, req.Amount, operatorID, req.Remark)
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(
		"Quota revoked from member {{quota}}",
		map[string]any{"quota": logger.FormatQuota(int(applied))},
	))
	recordManageAudit(c, manageAuditActionQuotaRevoke, map[string]any{
		"department_id": departmentID,
		"user_id":       strconv.Itoa(userID),
		"amount":        applied,
	})
	common.ApiSuccess(c, nil)
}

// GrantDepartmentMemberQuotaBatch grants the same amount to every selected
// team-less member of a department.
func GrantDepartmentMemberQuotaBatch(c *gin.Context) {
	departmentID, err := strconv.Atoi(c.Param("id"))
	if err != nil || departmentID <= 0 {
		common.ApiErrorMsg(c, "invalid department")
		return
	}
	var req struct {
		UserIDs []string `json:"user_ids"`
		Amount  int64    `json:"amount"`
		Remark  string   `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Amount <= 0 {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	userIDs, ok := parseQuotaUserIDs(req.UserIDs)
	if !ok {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	if !authorizeDepartmentQuota(c, departmentID) {
		return
	}
	applied, err := model.GrantDepartmentMemberQuotaBatch(departmentID, userIDs, req.Amount, c.GetInt("id"), req.Remark)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	for _, userID := range userIDs {
		model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(
			"Quota allocated to member {{quota}}",
			map[string]any{"quota": logger.FormatQuota(int(req.Amount))},
		))
	}
	recordManageAudit(c, manageAuditActionQuotaAllocate, map[string]any{
		"department_id": departmentID,
		"user_ids":      userIDs,
		"amount":        applied,
	})
	common.ApiSuccess(c, nil)
}

// RevokeDepartmentMemberQuotaBatch moves the same amount back from every
// selected team-less member.
func RevokeDepartmentMemberQuotaBatch(c *gin.Context) {
	departmentID, err := strconv.Atoi(c.Param("id"))
	if err != nil || departmentID <= 0 {
		common.ApiErrorMsg(c, "invalid department")
		return
	}
	var req struct {
		UserIDs []string `json:"user_ids"`
		Amount  int64    `json:"amount"`
		Remark  string   `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Amount <= 0 {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	userIDs, ok := parseQuotaUserIDs(req.UserIDs)
	if !ok {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	if !authorizeDepartmentQuota(c, departmentID) {
		return
	}
	applied, err := model.RevokeDepartmentMemberQuotaBatch(departmentID, userIDs, req.Amount, c.GetInt("id"), req.Remark)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	for _, userID := range userIDs {
		model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(
			"Quota revoked from member {{quota}}",
			map[string]any{"quota": logger.FormatQuota(int(req.Amount))},
		))
	}
	recordManageAudit(c, manageAuditActionQuotaRevoke, map[string]any{
		"department_id": departmentID,
		"user_ids":      userIDs,
		"amount":        applied,
	})
	common.ApiSuccess(c, nil)
}

// SetDepartmentMemberAllocationMode switches a team-less member between a
// wallet funded by the department grant and the department pool itself.
func SetDepartmentMemberAllocationMode(c *gin.Context) {
	departmentID, err := strconv.Atoi(c.Param("id"))
	if err != nil || departmentID <= 0 {
		common.ApiErrorMsg(c, "invalid department")
		return
	}
	userID, err := strconv.Atoi(c.Param("userId"))
	if err != nil || userID <= 0 {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	var req struct {
		Mode string `json:"mode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "invalid allocation mode")
		return
	}
	if err := model.ValidateAllocationMode(req.Mode); err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	if !authorizeDepartmentQuota(c, departmentID) {
		return
	}
	if err := model.SetDepartmentMemberAllocationMode(departmentID, userID, req.Mode, c.GetInt("id")); err != nil {
		common.ApiError(c, err)
		return
	}
	message := "Member switched to fixed allocation"
	if req.Mode == model.AllocationModeInherit {
		message = "Member switched to inherited quota"
	}
	model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(message))
	recordManageAudit(c, manageAuditActionQuotaMode, map[string]any{
		"department_id": departmentID,
		"user_id":       strconv.Itoa(userID),
		"mode":          req.Mode,
	})
	common.ApiSuccess(c, nil)
}
