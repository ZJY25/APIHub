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

type projectRequest struct {
	Id           int    `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	DepartmentId int    `json:"department_id"`
	OwnerUserId  int    `json:"owner_user_id,string"`
}

type projectMemberResponse struct {
	UserId      int    `json:"user_id,string"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

type projectResponse struct {
	model.Project
	QuotaRemaining int64                   `json:"quota_remaining"`
	Members        []projectMemberResponse `json:"members"`
}

// projectScopeAllows reports whether the requester may manage the project
// within their data scope. Platform roles see everything; a department manager
// is limited to projects funded by their department; a team lead may read
// projects their team members belong to.
func projectScopeAllows(scope authz.DataScope, project model.Project) bool {
	switch scope.Kind {
	case authz.ScopeAll:
		return true
	case authz.ScopeDepartment:
		return scope.DepartmentId == project.DepartmentId
	default:
		return false
	}
}

func loadProjectResponses(projects []model.Project) ([]projectResponse, error) {
	result := make([]projectResponse, 0, len(projects))
	if len(projects) == 0 {
		return result, nil
	}
	projectIDs := make([]int, 0, len(projects))
	for _, project := range projects {
		projectIDs = append(projectIDs, int(project.Id))
	}
	var members []model.ProjectMember
	if err := model.DB.Where("project_id IN ?", projectIDs).
		Order("project_id asc, user_id asc").Find(&members).Error; err != nil {
		return nil, err
	}
	userIDs := make([]int, 0, len(members))
	for _, member := range members {
		userIDs = append(userIDs, member.UserId)
	}
	names := map[int]projectMemberResponse{}
	if len(userIDs) > 0 {
		var users []model.User
		if err := model.DB.Select("id", "username", "display_name").
			Where("id IN ?", userIDs).Find(&users).Error; err != nil {
			return nil, err
		}
		for _, user := range users {
			names[user.Id] = projectMemberResponse{
				UserId:      user.Id,
				Username:    user.Username,
				DisplayName: user.DisplayName,
			}
		}
	}
	membersByProject := map[int][]projectMemberResponse{}
	for _, member := range members {
		item := names[member.UserId]
		item.Role = member.Role
		membersByProject[int(member.ProjectId)] = append(membersByProject[int(member.ProjectId)], item)
	}
	for _, project := range projects {
		projectMembers := membersByProject[int(project.Id)]
		if projectMembers == nil {
			projectMembers = []projectMemberResponse{}
		}
		result = append(result, projectResponse{
			Project:        project,
			QuotaRemaining: project.QuotaBudget - project.QuotaAllocated,
			Members:        projectMembers,
		})
	}
	return result, nil
}

// GetProjects returns the projects visible to the requester with their members.
func GetProjects(c *gin.Context) {
	scope := authz.ScopeFor(c.GetInt("id"), c.GetInt("role"))
	if scope.Kind == authz.ScopeSelf {
		common.ApiSuccess(c, []projectResponse{})
		return
	}
	query := model.DB.Model(&model.Project{}).Order("name asc")
	switch scope.Kind {
	case authz.ScopeDepartment:
		query = query.Where("department_id = ?", scope.DepartmentId)
	case authz.ScopeTeam:
		userIDs, _ := scope.UserIDs()
		if len(userIDs) == 0 {
			common.ApiSuccess(c, []projectResponse{})
			return
		}
		var projectIDs []int
		if err := model.DB.Model(&model.ProjectMember{}).
			Where("user_id IN ?", userIDs).
			Distinct("project_id").Pluck("project_id", &projectIDs).Error; err != nil {
			common.ApiError(c, err)
			return
		}
		if len(projectIDs) == 0 {
			common.ApiSuccess(c, []projectResponse{})
			return
		}
		query = query.Where("id IN ?", projectIDs)
	}
	var projects []model.Project
	if err := query.Find(&projects).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := loadProjectResponses(projects)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}

func CreateProject(c *gin.Context) {
	var req projectRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Name == "" || req.DepartmentId <= 0 {
		common.ApiErrorMsg(c, "invalid project")
		return
	}
	var department model.Department
	if err := model.DB.Select("id", "status").First(&department, req.DepartmentId).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "department not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	if department.Status != model.OrgStatusEnabled {
		common.ApiErrorMsg(c, "department is disabled")
		return
	}
	scope := authz.ScopeFor(c.GetInt("id"), c.GetInt("role"))
	if !projectScopeAllows(scope, model.Project{DepartmentId: req.DepartmentId}) {
		common.ApiErrorMsg(c, "no permission to create a project in this department")
		return
	}
	project := model.Project{
		Name:          req.Name,
		Description:   req.Description,
		DepartmentId:  req.DepartmentId,
		OwnerUserId:   req.OwnerUserId,
		Status:        model.OrgStatusEnabled,
		PolicyVersion: 1,
		Source:        model.OrgSourceManual,
	}
	if err := model.DB.Create(&project).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	if req.OwnerUserId > 0 {
		if err := model.AddProjectMember(int(project.Id), req.OwnerUserId, "owner"); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	recordManageAudit(c, manageAuditActionOrganization, map[string]any{
		"project_id":    project.Id,
		"department_id": project.DepartmentId,
	})
	common.ApiSuccess(c, project)
}

func UpdateProject(c *gin.Context) {
	var req projectRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Id <= 0 || req.Name == "" {
		common.ApiErrorMsg(c, "invalid project")
		return
	}
	project, err := model.GetProject(req.Id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "project not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	scope := authz.ScopeFor(c.GetInt("id"), c.GetInt("role"))
	if !projectScopeAllows(scope, *project) {
		common.ApiErrorMsg(c, "no permission to edit this project")
		return
	}
	updates := map[string]any{
		"name":        req.Name,
		"description": req.Description,
	}
	if req.OwnerUserId > 0 {
		updates["owner_user_id"] = req.OwnerUserId
	}
	if err := model.DB.Model(&model.Project{}).Where("id = ?", req.Id).Updates(updates).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// SetProjectStatus closes or reopens a project. Closing bumps the policy
// version so keys bound to the project are rejected on their next request.
func SetProjectStatus(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid project")
		return
	}
	var req struct {
		Status int `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil ||
		(req.Status != model.OrgStatusEnabled && req.Status != model.OrgStatusDisabled) {
		common.ApiErrorMsg(c, "invalid project status")
		return
	}
	project, err := model.GetProject(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "project not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	if !projectScopeAllows(authz.ScopeFor(c.GetInt("id"), c.GetInt("role")), *project) {
		common.ApiErrorMsg(c, "no permission to change this project")
		return
	}
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Project{}).Where("id = ?", id).
			Update("status", req.Status).Error; err != nil {
			return err
		}
		if req.Status == model.OrgStatusEnabled {
			return nil
		}
		return model.BumpOrgPolicyVersion(tx, 0, 0, id)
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
		"project_id": id,
		"status":     req.Status,
	})
	common.ApiSuccess(c, nil)
}

func DeleteProject(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid project")
		return
	}
	project, err := model.GetProject(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "project not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	if !projectScopeAllows(authz.ScopeFor(c.GetInt("id"), c.GetInt("role")), *project) {
		common.ApiErrorMsg(c, "no permission to delete this project")
		return
	}
	var tokenCount int64
	if err := model.DB.Model(&model.Token{}).Where("project_id = ?", id).Count(&tokenCount).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	if tokenCount > 0 {
		common.ApiErrorMsg(c, "delete the API keys of this project first")
		return
	}
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("project_id = ?", id).Delete(&model.ProjectMember{}).Error; err != nil {
			return err
		}
		return tx.Delete(&model.Project{}, id).Error
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := authz.RefreshRoleState(); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

func AddProjectMember(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid project")
		return
	}
	var req struct {
		UserId int    `json:"user_id,string"`
		Role   string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.UserId <= 0 {
		common.ApiErrorMsg(c, "invalid project member")
		return
	}
	project, err := model.GetProject(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "project not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	if !projectScopeAllows(authz.ScopeFor(c.GetInt("id"), c.GetInt("role")), *project) {
		common.ApiErrorMsg(c, "no permission to manage this project")
		return
	}
	if err := model.AddProjectMember(id, req.UserId, req.Role); err != nil {
		if errors.Is(err, model.ErrProjectMemberExists) {
			common.ApiErrorMsg(c, "user is already a project member")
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

func RemoveProjectMember(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		common.ApiErrorMsg(c, "invalid project")
		return
	}
	userID, err := strconv.Atoi(c.Param("userId"))
	if err != nil || userID <= 0 {
		common.ApiErrorMsg(c, "invalid user")
		return
	}
	project, err := model.GetProject(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			common.ApiErrorMsg(c, "project not found")
			return
		}
		common.ApiError(c, err)
		return
	}
	if !projectScopeAllows(authz.ScopeFor(c.GetInt("id"), c.GetInt("role")), *project) {
		common.ApiErrorMsg(c, "no permission to manage this project")
		return
	}
	if err := model.RemoveProjectMember(id, userID); err != nil {
		if errors.Is(err, model.ErrProjectMemberNotMember) {
			common.ApiErrorMsg(c, "user is not a project member")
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
