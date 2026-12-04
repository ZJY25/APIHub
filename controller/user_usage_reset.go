package controller

import (
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type resetUserUsageRequest struct {
	Ids []string `json:"ids"`
}

// ResetUserUsage clears the accumulated usage counters of the selected users.
// The usage they contributed to an inherited department/team pool is released
// too, so a later allocation is not reduced by usage that has already been
// cleared. Consumption logs are kept, so users still see their history.
func ResetUserUsage(c *gin.Context) {
	var req resetUserUsageRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	userIds := make([]int, 0, len(req.Ids))
	seen := make(map[int]struct{}, len(req.Ids))
	for _, raw := range req.Ids {
		userId, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || userId <= 0 {
			common.ApiErrorT(c, "Invalid parameters")
			return
		}
		if _, ok := seen[userId]; ok {
			continue
		}
		seen[userId] = struct{}{}
		userIds = append(userIds, userId)
	}
	if len(userIds) == 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	users := make([]model.User, 0, len(userIds))
	if err := model.DB.Select("id", "username", "role").
		Where("id IN ?", userIds).Find(&users).Error; err != nil {
		common.ApiError(c, err)
		return
	}
	if len(users) == 0 {
		common.ApiErrorT(c, "User does not exist")
		return
	}
	for i := range users {
		if !canManageUserTarget(c, &users[i]) {
			common.ApiErrorT(c, "No permission to update users of same or higher permission level")
			return
		}
	}

	result, err := model.ResetUserUsage(userIds)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	for _, snapshot := range result.Users {
		recordManageAuditFor(c, snapshot.UserId, "user.usage_reset", map[string]any{
			"id":              snapshot.UserId,
			"username":        snapshot.Username,
			"used_before":     snapshot.UsedQuota,
			"from":            snapshot.UsedQuota,
			"to":              0,
			"target_username": snapshot.Username,
		})
	}
	common.ApiSuccessT(c, "Usage reset successfully", gin.H{"users": result.Users})
}

// ResetAllUserUsage clears accumulated usage for every user and every shared
// department/team pool. Consumption logs are kept.
func ResetAllUserUsage(c *gin.Context) {
	count, err := model.ResetAllUserUsage()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "user.usage_reset_all", map[string]any{"count": count})
	common.ApiSuccessT(c, "Usage reset successfully", gin.H{"users_reset": count})
}
