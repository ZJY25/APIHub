package controller

import (
	"errors"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service/authz"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const manageAuditActionOrganization = "user.organization"

type orgUnitRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type orgTeamRequest struct {
	DepartmentId int    `json:"department_id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
}

type userOrganizationRequest struct {
	OrgLevel     string `json:"org_level"`
	DepartmentId int    `json:"department_id"`
	TeamId       int    `json:"team_id"`
}

type orgTeamResponse struct {
	model.Team
	MemberCount int64 `json:"member_count"`
}

type orgDepartmentResponse struct {
	model.Department
	MemberCount int64             `json:"member_count"`
	Teams       []orgTeamResponse `json:"teams"`
}

// GetOrganizationTree returns every department with its teams and member counts.
func GetOrganizationTree(c *gin.Context) {
	var departments []model.Department
	if err := model.DB.Order("name asc").Find(&departments).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	var teams []model.Team
	if err := model.DB.Order("name asc").Find(&teams).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	teamCounts := map[int]int64{}
	var teamRows []struct {
		TeamId int
		Total  int64
	}
	if err := model.DB.Model(&model.User{}).
		Select("team_id, count(*) as total").
		Where("team_id > 0").
		Group("team_id").
		Scan(&teamRows).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	for _, row := range teamRows {
		teamCounts[row.TeamId] = row.Total
	}
	departmentCounts := map[int]int64{}
	var departmentRows []struct {
		DepartmentId int
		Total        int64
	}
	if err := model.DB.Model(&model.User{}).
		Select("department_id, count(*) as total").
		Where("department_id > 0").
		Group("department_id").
		Scan(&departmentRows).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	for _, row := range departmentRows {
		departmentCounts[row.DepartmentId] = row.Total
	}
	byDepartment := make(map[int][]orgTeamResponse, len(departments))
	for _, team := range teams {
		byDepartment[team.DepartmentId] = append(byDepartment[team.DepartmentId], orgTeamResponse{
			Team:        team,
			MemberCount: teamCounts[int(team.Id)],
		})
	}
	result := make([]orgDepartmentResponse, 0, len(departments))
	for _, department := range departments {
		departmentTeams := byDepartment[int(department.Id)]
		if departmentTeams == nil {
			departmentTeams = []orgTeamResponse{}
		}
		result = append(result, orgDepartmentResponse{
			Department:  department,
			MemberCount: departmentCounts[int(department.Id)],
			Teams:       departmentTeams,
		})
	}
	common.ApiSuccess(c, result)
}

func CreateDepartment(c *gin.Context) {
	var req orgUnitRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" {
		common.ApiErrorMsg(c, "invalid department name")
		return
	}
	department := model.Department{
		Name:          req.Name,
		Description:   req.Description,
		Status:        model.OrgStatusEnabled,
		PolicyVersion: 1,
		Source:        model.OrgSourceManual,
	}
	if err := model.DB.Create(&department).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, department)
}

func UpdateDepartment(c *gin.Context) {
	var req struct {
		Id int `json:"id"`
		orgUnitRequest
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Id <= 0 || req.Name == "" {
		common.ApiErrorMsg(c, "invalid department")
		return
	}
	result := model.DB.Model(&model.Department{}).Where("id = ?", req.Id).
		Updates(map[string]any{"name": req.Name, "description": req.Description})
	if result.Error != nil {
		common.ApiError(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		common.ApiErrorMsg(c, "department not found")
		return
	}
	common.ApiSuccess(c, nil)
}

func DeleteDepartment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid department")
		return
	}
	var teamCount int64
	if err := model.DB.Model(&model.Team{}).Where("department_id = ?", id).Count(&teamCount).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	if teamCount > 0 {
		common.ApiErrorMsg(c, "remove the teams of this department first")
		return
	}
	var projectCount int64
	if err := model.DB.Model(&model.Project{}).Where("department_id = ?", id).Count(&projectCount).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	if projectCount > 0 {
		common.ApiErrorMsg(c, "close the projects of this department first")
		return
	}
	model.DB.Model(&model.User{}).Where("department_id = ?", id).
		Updates(map[string]any{"department_id": 0, "team_id": 0})
	if err := model.DB.Delete(&model.Department{}, id).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	if err := authz.RefreshRoleState(); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// SetDepartmentStatus stops or resumes a department. Stopping bumps the policy
// version of the department, its teams, and its projects, so keys issued before
// the change are re-evaluated on their next request.
func SetDepartmentStatus(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid department")
		return
	}
	var req struct {
		Status int `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil ||
		(req.Status != model.OrgStatusEnabled && req.Status != model.OrgStatusDisabled) {
		common.ApiErrorMsg(c, "invalid department status")
		return
	}
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		var department model.Department
		if err := tx.Select("id", "status").First(&department, id).Error; err != nil {
			return err
		}
		if department.Status == req.Status {
			return nil
		}
		if err := tx.Model(&model.Department{}).Where("id = ?", id).
			Update("status", req.Status).Error; err != nil {
			return err
		}
		if req.Status == model.OrgStatusEnabled {
			return nil
		}
		return model.BumpDepartmentPolicyVersion(tx, id)
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := authz.RefreshRoleState(); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionOrganization, map[string]any{
		"department_id": id,
		"status":        req.Status,
	})
	common.ApiSuccess(c, nil)
}

// SetTeamStatus stops or resumes a team and bumps its policy version so keys
// issued against the team are re-evaluated.
func SetTeamStatus(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	var req struct {
		Status int `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil ||
		(req.Status != model.OrgStatusEnabled && req.Status != model.OrgStatusDisabled) {
		common.ApiErrorMsg(c, "invalid team status")
		return
	}
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		var team model.Team
		if err := tx.Select("id", "status").First(&team, id).Error; err != nil {
			return err
		}
		if team.Status == req.Status {
			return nil
		}
		if err := tx.Model(&model.Team{}).Where("id = ?", id).
			Update("status", req.Status).Error; err != nil {
			return err
		}
		if req.Status == model.OrgStatusEnabled {
			return nil
		}
		return model.BumpOrgPolicyVersion(tx, 0, id, 0)
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := authz.RefreshRoleState(); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionOrganization, map[string]any{
		"team_id": id,
		"status":  req.Status,
	})
	common.ApiSuccess(c, nil)
}

func CreateTeam(c *gin.Context) {
	var req orgTeamRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" || req.DepartmentId <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	var department model.Department
	if err := model.DB.First(&department, req.DepartmentId).Error; err != nil {
		common.ApiErrorMsg(c, "department not found")
		return
	}
	team := model.Team{
		DepartmentId:  req.DepartmentId,
		Name:          req.Name,
		Description:   req.Description,
		Status:        model.OrgStatusEnabled,
		PolicyVersion: 1,
		Source:        model.OrgSourceManual,
	}
	if err := model.DB.Create(&team).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, team)
}

func UpdateTeam(c *gin.Context) {
	var req struct {
		Id int `json:"id"`
		orgTeamRequest
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Id <= 0 || req.Name == "" || req.DepartmentId <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	err := model.DB.Transaction(func(tx *gorm.DB) error {
		var current model.Team
		if err := tx.Select("id", "department_id").First(&current, req.Id).Error; err != nil {
			return err
		}
		result := tx.Model(&model.Team{}).Where("id = ?", req.Id).Updates(map[string]any{
			"name":          req.Name,
			"description":   req.Description,
			"department_id": req.DepartmentId,
		})
		if result.Error != nil {
			return result.Error
		}
		if current.DepartmentId != req.DepartmentId {
			// Moving a team changes which department policy the team obeys.
			if err := model.BumpOrgPolicyVersion(tx, current.DepartmentId, req.Id, 0); err != nil {
				return err
			}
			return model.BumpOrgPolicyVersion(tx, req.DepartmentId, 0, 0)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "team not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	if err := authz.RefreshRoleState(); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func DeleteTeam(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid team")
		return
	}
	if err := model.DB.Model(&model.User{}).Where("team_id = ?", id).Update("team_id", 0).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.DB.Delete(&model.Team{}, id).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	if err := authz.RefreshRoleState(); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// SetUserOrganization assigns a user to a department and team and sets the
// organizational level used to derive their authorization role. Billing no
// longer depends on the organization, so the user's group is left untouched.
func SetUserOrganization(c *gin.Context) {
	userID, err := strconv.Atoi(c.Param("id"))
	if err != nil || userID <= 0 {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	var req userOrganizationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorMsg(c, "invalid organization settings")
		return
	}
	switch req.OrgLevel {
	case "", authz.BuiltInRoleDeptManager, authz.BuiltInRoleTeamLead:
	default:
		common.ApiErrorMsg(c, "invalid organization level")
		return
	}
	if req.OrgLevel == authz.BuiltInRoleDeptManager && req.DepartmentId <= 0 {
		common.ApiErrorMsg(c, "department manager requires a department")
		return
	}
	if req.OrgLevel == authz.BuiltInRoleTeamLead && (req.DepartmentId <= 0 || req.TeamId <= 0) {
		common.ApiErrorMsg(c, "team lead requires a department and a team")
		return
	}
	var current model.User
	if err := model.DB.Select("id", "department_id", "team_id", "org_level").First(&current, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "user not found")
			return
		}
		common.ApiError(c, err)
		return
	}

	actorID := c.GetInt("id")
	actorRole := c.GetInt("role")
	if actorRole < common.RoleAdminUser {
		scope := authz.ScopeFor(actorID, actorRole)
		if scope.Kind != authz.ScopeDepartment || scope.DepartmentId <= 0 {
			common.ApiErrorMsg(c, "no permission to change organization placement")
			return
		}
		if current.DepartmentId != scope.DepartmentId {
			common.ApiErrorMsg(c, "no permission to change this user's organization")
			return
		}
		if req.DepartmentId != scope.DepartmentId {
			common.ApiErrorMsg(c, "cannot move a user out of your department")
			return
		}
		if current.OrgLevel == authz.BuiltInRoleDeptManager {
			common.ApiErrorMsg(c, "no permission to change another department manager")
			return
		}
		if req.OrgLevel == authz.BuiltInRoleDeptManager {
			common.ApiErrorMsg(c, "only superusers can appoint department managers")
			return
		}
		if userID == actorID {
			common.ApiErrorMsg(c, "cannot change your own organization placement")
			return
		}
	}
	if req.DepartmentId > 0 {
		var department model.Department
		if err := model.DB.First(&department, req.DepartmentId).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "department not found")
			return
		} else if err != nil {
			common.ApiError(c, err)
			return
		}
	}
	var team model.Team
	if req.TeamId > 0 {
		if err := model.DB.First(&team, req.TeamId).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "team not found")
			return
		} else if err != nil {
			common.ApiError(c, err)
			return
		}
		if req.DepartmentId > 0 && team.DepartmentId != req.DepartmentId {
			common.ApiErrorMsg(c, "team does not belong to the department")
			return
		}
	}

	updates := map[string]any{
		"org_level":     req.OrgLevel,
		"department_id": req.DepartmentId,
		"team_id":       req.TeamId,
	}
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", userID).Updates(updates).Error; err != nil {
			return err
		}
		if current.DepartmentId == req.DepartmentId && current.TeamId == req.TeamId {
			return nil
		}
		// Moving a member changes the organization policy behind their keys.
		if err := model.BumpOrgPolicyVersion(tx, current.DepartmentId, current.TeamId, 0); err != nil {
			return err
		}
		return model.BumpOrgPolicyVersion(tx, req.DepartmentId, req.TeamId, 0)
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, manageAuditActionOrganization, map[string]any{
		"user_id":       strconv.Itoa(userID),
		"org_level":     req.OrgLevel,
		"department_id": req.DepartmentId,
		"team_id":       req.TeamId,
	})
	if err := authz.RefreshRoleState(); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}
