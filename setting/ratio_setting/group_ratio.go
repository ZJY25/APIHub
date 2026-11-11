package ratio_setting

import (
	"encoding/json"
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/types"
)

var defaultGroupRatio = map[string]float64{
	"default": 1,
}

var groupRatioMap = types.NewRWMap[string, float64]()

// Groups are routing labels only: billing always uses a ratio of 1, and the
// map keeps the group names that channels, tokens and pricing may reference.
var defaultGroupGroupRatio = map[string]map[string]float64{}

var groupGroupRatioMap = types.NewRWMap[string, map[string]float64]()

var defaultGroupSpecialUsableGroup = map[string]map[string]string{}

type GroupRatioSetting struct {
	GroupRatio              *types.RWMap[string, float64]            `json:"group_ratio"`
	GroupGroupRatio         *types.RWMap[string, map[string]float64] `json:"group_group_ratio"`
	GroupSpecialUsableGroup *types.RWMap[string, map[string]string]  `json:"group_special_usable_group"`
}

var groupRatioSetting GroupRatioSetting

func init() {
	groupSpecialUsableGroup := types.NewRWMap[string, map[string]string]()
	groupSpecialUsableGroup.AddAll(defaultGroupSpecialUsableGroup)

	groupRatioMap.AddAll(defaultGroupRatio)
	groupGroupRatioMap.AddAll(defaultGroupGroupRatio)

	groupRatioSetting = GroupRatioSetting{
		GroupSpecialUsableGroup: groupSpecialUsableGroup,
		GroupRatio:              groupRatioMap,
		GroupGroupRatio:         groupGroupRatioMap,
	}

	config.GlobalConfig.Register("group_ratio_setting", &groupRatioSetting)
}

func GetGroupRatioSetting() *GroupRatioSetting {
	if groupRatioSetting.GroupSpecialUsableGroup == nil {
		groupRatioSetting.GroupSpecialUsableGroup = types.NewRWMap[string, map[string]string]()
		groupRatioSetting.GroupSpecialUsableGroup.AddAll(defaultGroupSpecialUsableGroup)
	}
	return &groupRatioSetting
}

func GetGroupRatioCopy() map[string]float64 {
	return groupRatioMap.ReadAll()
}

func ContainsGroupRatio(name string) bool {
	_, ok := groupRatioMap.Get(name)
	return ok
}

func GroupRatio2JSONString() string {
	return groupRatioMap.MarshalJSONString()
}

func UpdateGroupRatioByJSONString(jsonStr string) error {
	// Billing is group-independent: keep the configured group names so routing
	// and token-group validation still work, but normalize every ratio to 1.
	if err := types.LoadFromJsonString(groupRatioMap, jsonStr); err != nil {
		return err
	}
	normalized := make(map[string]float64, len(groupRatioMap.ReadAll()))
	for name := range groupRatioMap.ReadAll() {
		normalized[name] = 1
	}
	return types.LoadFromJsonString(groupRatioMap, mustJSON(normalized))
}

func mustJSON(value map[string]float64) string {
	bytes, err := common.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(bytes)
}

// GetGroupRatio returns the billing multiplier of a group. Group ratios are
// no longer configurable: every request is billed with a ratio of 1.
func GetGroupRatio(name string) float64 {
	return 1
}

// GetGroupGroupRatio returns a per-user-group override. Overrides are disabled
// together with the group ratio system.
func GetGroupGroupRatio(userGroup, usingGroup string) (float64, bool) {
	return -1, false
}

func GroupGroupRatio2JSONString() string {
	return groupGroupRatioMap.MarshalJSONString()
}

func UpdateGroupGroupRatioByJSONString(_ string) error {
	// Per-group overrides are disabled together with the group ratio system.
	return types.LoadFromJsonString(groupGroupRatioMap, "{}")
}

func CheckGroupRatio(jsonStr string) error {
	checkGroupRatio := make(map[string]float64)
	err := json.Unmarshal([]byte(jsonStr), &checkGroupRatio)
	if err != nil {
		return err
	}
	for name, ratio := range checkGroupRatio {
		if ratio < 0 {
			return errors.New("group ratio must be not less than 0: " + name)
		}
	}
	return nil
}
