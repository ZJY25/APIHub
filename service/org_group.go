package service

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"gorm.io/gorm"
)

const (
	// TeamGroupPrefix marks the legacy internal billing group that older builds
	// derived from a team. Team groups are no longer created; the prefix only
	// remains so residual configuration can be filtered and removed.
	TeamGroupPrefix = "team:"
	// DefaultChannelGroup is the shared channel group that token requests use.
	DefaultChannelGroup = "default"
)

// IsTeamGroup reports whether the group name is a legacy team billing group.
func IsTeamGroup(group string) bool {
	return strings.HasPrefix(group, TeamGroupPrefix)
}

// CleanupLegacyTeamGroups removes the team-derived groups that earlier builds
// wrote into the group ratio settings. Group ratios no longer affect billing,
// so only the residual configuration is cleared.
func CleanupLegacyTeamGroups(db *gorm.DB) error {
	ratios := ratio_setting.GetGroupRatioCopy()
	changed := false
	for name := range ratios {
		if IsTeamGroup(name) {
			delete(ratios, name)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	bytes, err := common.Marshal(ratios)
	if err != nil {
		return err
	}
	return model.UpdateOption("group_ratio_setting.group_ratio", string(bytes))
}
