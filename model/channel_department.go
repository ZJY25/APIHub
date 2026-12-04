package model

import (
	"slices"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ChannelDepartment binds a channel to a department. A channel without any row
// here is public: every user may route through it. A bound channel is only
// reachable by members of the listed departments.
type ChannelDepartment struct {
	ChannelId    int `json:"channel_id" gorm:"primaryKey;autoIncrement:false;index"`
	DepartmentId int `json:"department_id" gorm:"primaryKey;autoIncrement:false;index"`
}

func (ChannelDepartment) TableName() string {
	return "channel_departments"
}

// GetChannelDepartmentIds returns the departments bound to one channel.
func GetChannelDepartmentIds(channelId int) ([]int, error) {
	ids := make([]int, 0)
	if channelId <= 0 {
		return ids, nil
	}
	err := DB.Model(&ChannelDepartment{}).Where("channel_id = ?", channelId).Order("department_id").Pluck("department_id", &ids).Error
	return ids, err
}

// GetAllChannelDepartments loads every channel→departments binding in one query
// so list responses can be filled without an N+1 lookup.
func GetAllChannelDepartments() (map[int][]int, error) {
	var bindings []ChannelDepartment
	if err := DB.Find(&bindings).Error; err != nil {
		return nil, err
	}
	byChannel := make(map[int][]int, len(bindings))
	for _, binding := range bindings {
		byChannel[binding.ChannelId] = append(byChannel[binding.ChannelId], binding.DepartmentId)
	}
	return byChannel, nil
}

// FillChannelDepartmentIds writes DepartmentIds on the given channels. A failed
// lookup leaves the fields empty so the response stays readable; the caller is
// an admin view, not a routing decision.
func FillChannelDepartmentIds(channels []*Channel) {
	if len(channels) == 0 {
		return
	}
	byChannel, err := GetAllChannelDepartments()
	if err != nil {
		return
	}
	for _, channel := range channels {
		if channel == nil {
			continue
		}
		channel.DepartmentIds = byChannel[channel.Id]
	}
}

// SaveChannelDepartments replaces the bindings of this channel with
// DepartmentIds. Duplicate and non-positive department ids are dropped.
func (channel *Channel) SaveChannelDepartments(tx *gorm.DB) error {
	useDB := DB
	if tx != nil {
		useDB = tx
	}
	if err := useDB.Where("channel_id = ?", channel.Id).Delete(&ChannelDepartment{}).Error; err != nil {
		return err
	}
	departmentIds := make([]int, 0, len(channel.DepartmentIds))
	seen := make(map[int]struct{}, len(channel.DepartmentIds))
	for _, departmentId := range channel.DepartmentIds {
		if departmentId <= 0 {
			continue
		}
		if _, duplicate := seen[departmentId]; duplicate {
			continue
		}
		seen[departmentId] = struct{}{}
		departmentIds = append(departmentIds, departmentId)
	}
	slices.Sort(departmentIds)
	channel.DepartmentIds = departmentIds
	if len(departmentIds) == 0 {
		return nil
	}
	bindings := make([]ChannelDepartment, 0, len(departmentIds))
	for _, departmentId := range departmentIds {
		bindings = append(bindings, ChannelDepartment{ChannelId: channel.Id, DepartmentId: departmentId})
	}
	return useDB.Clauses(clause.OnConflict{DoNothing: true}).Create(&bindings).Error
}

func deleteChannelDepartmentsByChannelIds(tx *gorm.DB, channelIds []int) error {
	if len(channelIds) == 0 {
		return nil
	}
	return tx.Where("channel_id IN ?", channelIds).Delete(&ChannelDepartment{}).Error
}

// DeleteChannelDepartmentsByDepartmentId drops every binding of a department,
// which turns its channels back into public channels.
func DeleteChannelDepartmentsByDepartmentId(departmentId int) error {
	if departmentId <= 0 {
		return nil
	}
	return DB.Where("department_id = ?", departmentId).Delete(&ChannelDepartment{}).Error
}

// ApplyChannelDepartmentScope limits a channel query to what a member of
// departmentId may read: public channels (no binding rows) plus channels bound
// to that department. A non-positive department sees only public channels.
// Admins must not call this; they read every channel.
func ApplyChannelDepartmentScope(query *gorm.DB, departmentId int) *gorm.DB {
	const publicChannels = "id NOT IN (SELECT channel_id FROM channel_departments)"
	if departmentId <= 0 {
		return query.Where(publicChannels)
	}
	return query.Where(
		"("+publicChannels+") OR id IN (SELECT channel_id FROM channel_departments WHERE department_id = ?)",
		departmentId,
	)
}

// ChannelVisibleToDepartment reports whether a member of departmentId may read
// the channel: public channels are visible to everyone, a bound channel only to
// its departments.
func ChannelVisibleToDepartment(channelId int, departmentId int) (bool, error) {
	departmentIds, err := GetChannelDepartmentIds(channelId)
	if err != nil {
		return false, err
	}
	if len(departmentIds) == 0 {
		return true, nil
	}
	return departmentId > 0 && slices.Contains(departmentIds, departmentId), nil
}
