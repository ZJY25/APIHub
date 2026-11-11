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
)

type quotaMemberResponse struct {
	Id          int    `json:"id,string"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Quota       int    `json:"quota"`
	UsedQuota   int    `json:"used_quota"`
	OrgLevel    string `json:"org_level"`
}

type quotaTeamResponse struct {
	model.Team
	QuotaRemaining   int64                 `json:"quota_remaining"`
	CanManageMembers bool                  `json:"can_manage_members"`
	Members          []quotaMemberResponse `json:"members"`
}

type quotaDepartmentResponse struct {
	model.Department
	QuotaRemaining    int64                  `json:"quota_remaining"`
	QuotaVisible      bool                   `json:"quota_visible"`
	CanSetBudget      bool                   `json:"can_set_budget"`
	CanManageTeams    bool                   `json:"can_manage_teams"`
	CanManageProjects bool                   `json:"can_manage_projects"`
	Teams             []quotaTeamResponse    `json:"teams"`
	Projects          []quotaProjectResponse `json:"projects"`
}

type quotaProjectResponse struct {
	model.Project
	QuotaRemaining int64 `json:"quota_remaining"`
	CanManage      bool  `json:"can_manage"`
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
// department and its teams or projects. Department managers always qualify;
// superusers only step in when the department has no enabled manager.
func (a quotaActor) canManageDepartment(departmentID int) (bool, error) {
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
// quota inside a team. The team lead always qualifies; a department manager
// takes over only when the team has no enabled lead, and a superuser only when
// both the team lead and the department manager are missing.
func (a quotaActor) canManageTeamMembers(departmentID, teamID int, hasLead bool, hasManager bool) bool {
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
	for _, department := range departments {
		departmentIDs = append(departmentIDs, int(department.Id))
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
		if err := model.DB.Select("id", "username", "display_name", "quota", "used_quota", "org_level", "team_id").
			Where("team_id IN ?", teamIDs).Order("username asc").Find(&users).Error; err != nil {
			common.ApiError(c, err)
			return
		}
		for _, user := range users {
			membersByTeam[user.TeamId] = append(membersByTeam[user.TeamId], quotaMemberResponse{
				Id:          user.Id,
				Username:    user.Username,
				DisplayName: user.DisplayName,
				Quota:       user.Quota,
				UsedQuota:   user.UsedQuota,
				OrgLevel:    user.OrgLevel,
			})
		}
	}

	teamsByDepartment := make(map[int][]quotaTeamResponse, len(departments))
	for _, team := range teams {
		members := membersByTeam[int(team.Id)]
		if members == nil {
			members = []quotaMemberResponse{}
		}
		teamsByDepartment[team.DepartmentId] = append(teamsByDepartment[team.DepartmentId], quotaTeamResponse{
			Team:             team,
			QuotaRemaining:   team.QuotaAllocated - team.QuotaGranted,
			CanManageMembers: actor.canManageTeamMembers(team.DepartmentId, int(team.Id), leadsByTeam[int(team.Id)], managersByDepartment[team.DepartmentId]),
			Members:          members,
		})
	}

	projectQuery := model.DB.Model(&model.Project{}).Order("name asc")
	if len(departmentIDs) == 0 || scope.Kind == authz.ScopeTeam {
		// Projects belong to the department, so team-level viewers do not see
		// their parent's budget or project list.
		projectQuery = projectQuery.Where("1 = 0")
	} else {
		projectQuery = projectQuery.Where("department_id IN ?", departmentIDs)
	}
	var projects []model.Project
	if err := projectQuery.Find(&projects).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	projectsByDepartment := make(map[int][]quotaProjectResponse, len(departments))
	for _, project := range projects {
		canManage := (scope.Kind == authz.ScopeDepartment && scope.DepartmentId == project.DepartmentId) ||
			(actor.isSuperuser() && !managersByDepartment[project.DepartmentId])
		projectsByDepartment[project.DepartmentId] = append(projectsByDepartment[project.DepartmentId],
			quotaProjectResponse{
				Project:        project,
				QuotaRemaining: project.QuotaBudget - project.QuotaAllocated,
				CanManage:      canManage,
			})
	}

	result := make([]quotaDepartmentResponse, 0, len(departments))
	for _, department := range departments {
		departmentTeams := teamsByDepartment[int(department.Id)]
		if departmentTeams == nil {
			departmentTeams = []quotaTeamResponse{}
		}
		departmentProjects := projectsByDepartment[int(department.Id)]
		if departmentProjects == nil {
			departmentProjects = []quotaProjectResponse{}
		}
		canManageDepartment := (scope.Kind == authz.ScopeDepartment && scope.DepartmentId == int(department.Id)) ||
			(actor.isSuperuser() && !managersByDepartment[int(department.Id)])
		quotaVisible := scope.Kind != authz.ScopeTeam
		departmentForResponse := department
		quotaRemaining := department.QuotaBudget - department.QuotaAllocated
		if !quotaVisible {
			departmentForResponse.QuotaBudget = 0
			departmentForResponse.QuotaAllocated = 0
			quotaRemaining = 0
		}
		result = append(result, quotaDepartmentResponse{
			Department:        departmentForResponse,
			QuotaRemaining:    quotaRemaining,
			QuotaVisible:      quotaVisible,
			CanSetBudget:      actor.isSuperuser(),
			CanManageTeams:    canManageDepartment,
			CanManageProjects: canManageDepartment,
			Teams:             departmentTeams,
			Projects:          departmentProjects,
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
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Budget < 0 {
		common.ApiErrorMsg(c, "invalid quota budget")
		return
	}
	if err := model.SetDepartmentBudget(departmentID, req.Budget, c.GetInt("id"), req.Remark); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionQuotaBudget, map[string]any{
		"department_id": departmentID,
		"budget":        req.Budget,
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
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Amount <= 0 {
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
	if err := model.AllocateTeamQuota(team.DepartmentId, teamID, req.Amount, c.GetInt("id"), req.Remark); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionQuotaAllocate, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"amount":        req.Amount,
	})
	common.ApiSuccess(c, nil)
}

// AllocateProjectQuota moves quota from a department budget to one of its
// projects.
func AllocateProjectQuota(c *gin.Context) {
	projectID, err := strconv.Atoi(c.Param("id"))
	if err != nil || projectID <= 0 {
		common.ApiErrorMsg(c, "invalid project")
		return
	}
	var req struct {
		Amount int64  `json:"amount"`
		Remark string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Amount <= 0 {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	project, err := model.GetProject(projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "project not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	actor := newQuotaActor(c)
	allowed, err := actor.canManageDepartment(project.DepartmentId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !allowed {
		common.ApiErrorMsg(c, "no permission to allocate quota for this project")
		return
	}
	if err := model.AllocateProjectQuota(project.DepartmentId, projectID, req.Amount, c.GetInt("id"), req.Remark); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionQuotaAllocate, map[string]any{
		"department_id": project.DepartmentId,
		"project_id":    projectID,
		"amount":        req.Amount,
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
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Amount <= 0 {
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
	if err := model.GrantMemberQuota(teamID, userID, req.Amount, c.GetInt("id"), req.Remark); err != nil {
		common.ApiError(c, err)
		return
	}
	model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(
		"Quota allocated to member {{quota}}",
		map[string]any{"quota": logger.FormatQuota(int(req.Amount))},
	))
	recordManageAudit(c, manageAuditActionQuotaAllocate, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"user_id":       strconv.Itoa(userID),
		"amount":        req.Amount,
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
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Amount <= 0 {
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
	if err := model.RevokeTeamQuota(team.DepartmentId, teamID, req.Amount, c.GetInt("id"), req.Remark); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionQuotaRevoke, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"amount":        req.Amount,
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
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Amount <= 0 {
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
	if err := model.RevokeMemberQuota(teamID, userID, req.Amount, c.GetInt("id"), req.Remark); err != nil {
		common.ApiError(c, err)
		return
	}
	model.RecordLog(userID, model.LogTypeSystem, common.NewMessage(
		"Quota revoked from member {{quota}}",
		map[string]any{"quota": logger.FormatQuota(int(req.Amount))},
	))
	recordManageAudit(c, manageAuditActionQuotaRevoke, map[string]any{
		"department_id": team.DepartmentId,
		"team_id":       teamID,
		"user_id":       strconv.Itoa(userID),
		"amount":        req.Amount,
	})
	common.ApiSuccess(c, nil)
}

// RevokeProjectQuota returns quota from a project to its department.
func RevokeProjectQuota(c *gin.Context) {
	projectID, err := strconv.Atoi(c.Param("id"))
	if err != nil || projectID <= 0 {
		common.ApiErrorMsg(c, "invalid project")
		return
	}
	var req struct {
		Amount int64  `json:"amount"`
		Remark string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Amount <= 0 {
		common.ApiErrorMsg(c, "invalid quota amount")
		return
	}
	project, err := model.GetProject(projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "project not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	actor := newQuotaActor(c)
	allowed, err := actor.canManageDepartment(project.DepartmentId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !allowed {
		common.ApiErrorMsg(c, "no permission to revoke quota for this project")
		return
	}
	if err := model.RevokeProjectQuota(project.DepartmentId, projectID, req.Amount, c.GetInt("id"), req.Remark); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionQuotaRevoke, map[string]any{
		"department_id": project.DepartmentId,
		"project_id":    projectID,
		"amount":        req.Amount,
	})
	common.ApiSuccess(c, nil)
}
