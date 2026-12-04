package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

type FlowQuotaData struct {
	UserID   int    `json:"user_id,string,omitempty" gorm:"type:bigint;column:user_id"`
	Username string `json:"username,omitempty" gorm:"column:username"`
	NodeName string `json:"node_name,omitempty" gorm:"column:node_name"`
	// DepartmentID and DepartmentName are resolved from the user's organization
	// unit after the aggregate query, so they are not columns of quota_data.
	DepartmentID   int    `json:"department_id,omitempty" gorm:"-"`
	DepartmentName string `json:"department_name,omitempty" gorm:"-"`
	TokenID        int    `json:"token_id,omitempty" gorm:"column:token_id"`
	TokenName      string `json:"token_name,omitempty" gorm:"-"`
	ChannelID      int    `json:"channel_id,omitempty" gorm:"column:channel_id"`
	ChannelName    string `json:"channel_name,omitempty" gorm:"-"`
	ModelName      string `json:"model_name" gorm:"column:model_name"`
	TokenUsed      int    `json:"token_used" gorm:"column:token_used"`
	Count          int    `json:"count" gorm:"column:count"`
	Quota          int    `json:"quota" gorm:"column:quota"`
}

func GetFlowQuotaData(startTime int64, endTime int64, username string, userID int, role int) ([]*FlowQuotaData, error) {
	switch {
	case role >= common.RoleRootUser:
		return getRootFlowQuotaData(startTime, endTime, username)
	case role >= common.RoleAdminUser:
		return getAdminFlowQuotaData(startTime, endTime, username)
	default:
		return getSelfFlowQuotaData(startTime, endTime, userID)
	}
}

func flowQuotaBaseQuery(startTime int64, endTime int64) *gorm.DB {
	query := DB.Table("quota_data").
		Where("created_at >= ? and created_at <= ?", startTime, endTime)
	return query
}

func getSelfFlowQuotaData(startTime int64, endTime int64, userID int) ([]*FlowQuotaData, error) {
	rows := make([]*FlowQuotaData, 0)
	err := flowQuotaBaseQuery(startTime, endTime).
		Select("token_id, model_name, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used").
		Where("user_id = ?", userID).
		Group("token_id, model_name").
		Order("quota DESC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, fillFlowTokenNames(rows)
}

func getAdminFlowQuotaData(startTime int64, endTime int64, username string) ([]*FlowQuotaData, error) {
	rows := make([]*FlowQuotaData, 0)
	query := flowQuotaBaseQuery(startTime, endTime).
		Select("user_id, username, model_name, channel_id, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used")
	if username != "" {
		query = query.Where("username = ?", username)
	}
	err := query.
		Group("user_id, username, model_name, channel_id").
		Order("quota DESC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	if err := fillFlowChannelNames(rows); err != nil {
		return rows, err
	}
	return rows, fillFlowDepartmentNames(rows)
}

func getRootFlowQuotaData(startTime int64, endTime int64, username string) ([]*FlowQuotaData, error) {
	rows := make([]*FlowQuotaData, 0)
	query := flowQuotaBaseQuery(startTime, endTime).
		Select("user_id, username, node_name, token_id, model_name, channel_id, sum(count) as count, sum(quota) as quota, sum(token_used) as token_used")
	if username != "" {
		query = query.Where("username = ?", username)
	}
	err := query.
		Group("user_id, username, node_name, token_id, model_name, channel_id").
		Order("quota DESC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	if err := fillFlowTokenNames(rows); err != nil {
		return rows, err
	}
	if err := fillFlowChannelNames(rows); err != nil {
		return rows, err
	}
	return rows, fillFlowDepartmentNames(rows)
}

func fillFlowTokenNames(rows []*FlowQuotaData) error {
	tokenIDSet := make(map[int]struct{})
	tokenIDs := make([]int, 0)
	for _, row := range rows {
		if row.TokenID == 0 {
			continue
		}
		if _, ok := tokenIDSet[row.TokenID]; ok {
			continue
		}
		tokenIDSet[row.TokenID] = struct{}{}
		tokenIDs = append(tokenIDs, row.TokenID)
	}
	if len(tokenIDs) == 0 {
		return nil
	}

	var tokens []struct {
		Id   int    `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	if err := DB.Model(&Token{}).Select("id, name").Where("id IN ?", tokenIDs).Find(&tokens).Error; err != nil {
		return err
	}
	tokenNameByID := make(map[int]string, len(tokens))
	for _, token := range tokens {
		tokenNameByID[token.Id] = token.Name
	}
	// Deleted tokens are intentionally not resolved here: leave TokenName empty
	// so the frontend can render a localized "deleted (id)" label instead.
	for _, row := range rows {
		if name := tokenNameByID[row.TokenID]; name != "" {
			row.TokenName = name
		}
	}
	return nil
}

func fillFlowChannelNames(rows []*FlowQuotaData) error {
	channelIDSet := make(map[int]struct{})
	channelIDs := make([]int, 0)
	for _, row := range rows {
		if row.ChannelID == 0 {
			continue
		}
		if _, ok := channelIDSet[row.ChannelID]; ok {
			continue
		}
		channelIDSet[row.ChannelID] = struct{}{}
		channelIDs = append(channelIDs, row.ChannelID)
	}
	if len(channelIDs) == 0 {
		return nil
	}

	channelNameByID := make(map[int]string, len(channelIDs))
	if common.MemoryCacheEnabled {
		for _, channelID := range channelIDs {
			if channel, err := CacheGetChannel(channelID); err == nil {
				channelNameByID[channelID] = channel.Name
			}
		}
	} else {
		var channels []struct {
			Id   int    `gorm:"column:id"`
			Name string `gorm:"column:name"`
		}
		if err := DB.Table("channels").Select("id, name").Where("id IN ?", channelIDs).Find(&channels).Error; err != nil {
			return err
		}
		for _, channel := range channels {
			channelNameByID[channel.Id] = channel.Name
		}
	}
	for _, row := range rows {
		if name := channelNameByID[row.ChannelID]; name != "" {
			row.ChannelName = name
			continue
		}
		if row.ChannelID > 0 {
			row.ChannelName = fmt.Sprintf("channel-%d", row.ChannelID)
		}
	}
	return nil
}

// fillFlowDepartmentNames resolves each row's organization path from the user
// who made the requests. Departments are flat and own teams, so the label is
// "Department / Team" when the user belongs to a team, and just the department
// name otherwise. Users without a department keep an empty label so the
// frontend can render a localized "Unassigned".
func fillFlowDepartmentNames(rows []*FlowQuotaData) error {
	userIDs := make([]int, 0)
	userIDSet := make(map[int]struct{})
	for _, row := range rows {
		if row.UserID == 0 {
			continue
		}
		if _, ok := userIDSet[row.UserID]; ok {
			continue
		}
		userIDSet[row.UserID] = struct{}{}
		userIDs = append(userIDs, row.UserID)
	}
	if len(userIDs) == 0 {
		return nil
	}

	var users []struct {
		Id           int `gorm:"column:id"`
		DepartmentId int `gorm:"column:department_id"`
		TeamId       int `gorm:"column:team_id"`
	}
	if err := DB.Model(&User{}).Select("id, department_id, team_id").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
		return err
	}

	departmentIDs := make([]int, 0)
	teamIDs := make([]int, 0)
	departmentIDSet := make(map[int]struct{})
	teamIDSet := make(map[int]struct{})
	userDepartment := make(map[int]int, len(users))
	userTeam := make(map[int]int, len(users))
	for _, user := range users {
		userDepartment[user.Id] = user.DepartmentId
		userTeam[user.Id] = user.TeamId
		if user.DepartmentId > 0 {
			if _, ok := departmentIDSet[user.DepartmentId]; !ok {
				departmentIDSet[user.DepartmentId] = struct{}{}
				departmentIDs = append(departmentIDs, user.DepartmentId)
			}
		}
		if user.TeamId > 0 {
			if _, ok := teamIDSet[user.TeamId]; !ok {
				teamIDSet[user.TeamId] = struct{}{}
				teamIDs = append(teamIDs, user.TeamId)
			}
		}
	}

	departmentNames := make(map[int]string, len(departmentIDs))
	if len(departmentIDs) > 0 {
		var departments []struct {
			Id   uint   `gorm:"column:id"`
			Name string `gorm:"column:name"`
		}
		if err := DB.Model(&Department{}).Select("id, name").Where("id IN ?", departmentIDs).Find(&departments).Error; err != nil {
			return err
		}
		for _, department := range departments {
			departmentNames[int(department.Id)] = department.Name
		}
	}

	teamNames := make(map[int]string, len(teamIDs))
	if len(teamIDs) > 0 {
		var teams []struct {
			Id   uint   `gorm:"column:id"`
			Name string `gorm:"column:name"`
		}
		if err := DB.Model(&Team{}).Select("id, name").Where("id IN ?", teamIDs).Find(&teams).Error; err != nil {
			return err
		}
		for _, team := range teams {
			teamNames[int(team.Id)] = team.Name
		}
	}

	for _, row := range rows {
		departmentID := userDepartment[row.UserID]
		if departmentID == 0 {
			continue
		}
		row.DepartmentID = departmentID
		name := departmentNames[departmentID]
		if teamName := teamNames[userTeam[row.UserID]]; teamName != "" {
			if name == "" {
				name = teamName
			} else {
				name += " / " + teamName
			}
		}
		row.DepartmentName = name
	}
	return nil
}
