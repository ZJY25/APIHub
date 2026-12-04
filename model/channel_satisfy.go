package model

import (
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

// IsChannelAvailableForDepartment reports whether a channel serves a model for
// a user in departmentId: public channels always qualify, bound channels only
// for their departments.
func IsChannelAvailableForDepartment(departmentId int, modelName string, channelID int) bool {
	if modelName == "" || channelID <= 0 {
		return false
	}
	if !common.MemoryCacheEnabled {
		abilities, err := departmentAbilities(departmentId, modelName)
		if err != nil {
			return false
		}
		for _, ability := range abilities {
			if ability.ChannelId == channelID {
				return true
			}
		}
		return false
	}

	channelSyncLock.RLock()
	defer channelSyncLock.RUnlock()

	candidates := model2channels[modelName]
	if !slices.Contains(candidates, channelID) {
		normalized := ratio_setting.RoutingMatchModelName(modelName)
		if normalized == "" || normalized == modelName || !slices.Contains(model2channels[normalized], channelID) {
			return false
		}
	}
	departments := channel2departments[channelID]
	return len(departments) == 0 || (departmentId > 0 && slices.Contains(departments, departmentId))
}
