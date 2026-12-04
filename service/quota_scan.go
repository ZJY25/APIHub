package service

import (
	"context"
	"fmt"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"

	"gorm.io/gorm"
)

const quotaScanBatchSize = 200

// RunQuotaLowBalanceScan reminds every enabled user whose wallet is below the
// reminder threshold. It complements the event-driven reminder that only fires
// when a request crosses the threshold, so a user who stops calling still gets
// a notice. Inheriting members spend from an organization pool and keep the
// existing behavior of receiving no personal balance reminder.
func RunQuotaLowBalanceScan(ctx context.Context, report func(processed, total int)) (map[string]any, error) {
	summary := map[string]any{
		"enabled":   common.QuotaRemindScanEnabled,
		"checked":   0,
		"sent":      0,
		"threshold": common.QuotaRemindThreshold,
	}
	if !common.QuotaRemindScanEnabled {
		return summary, nil
	}

	var total int64
	if err := model.DB.Model(&model.User{}).
		Where("status = ?", common.UserStatusEnabled).
		Count(&total).Error; err != nil {
		return summary, err
	}
	if report != nil {
		report(0, int(total))
	}

	checked := 0
	sent := 0
	var users []model.User
	err := model.DB.
		Select("id", "email", "quota", "status", "setting", "allocation_mode").
		Where("status = ?", common.UserStatusEnabled).
		FindInBatches(&users, quotaScanBatchSize, func(_ *gorm.DB, _ int) error {
			for i := range users {
				if err := ctx.Err(); err != nil {
					return err
				}
				checked++
				if notifyLowBalanceUser(&users[i]) {
					sent++
				}
			}
			if report != nil {
				report(min(checked, int(total)), int(total))
			}
			return nil
		}).Error
	if err != nil {
		return summary, err
	}

	summary["checked"] = checked
	summary["sent"] = sent
	return summary, nil
}

// notifyLowBalanceUser sends one notice when the user is due and reports
// whether it was sent. Recovery above the threshold clears the dedup mark so a
// later drop can notify again.
func notifyLowBalanceUser(user *model.User) bool {
	key := fmt.Sprintf("quota_scan_alert:%d", user.Id)
	userSetting := user.GetSetting()

	threshold := float64(common.QuotaRemindThreshold)
	if userSetting.QuotaWarningThreshold != 0 {
		threshold = userSetting.QuotaWarningThreshold
	}
	if float64(user.Quota) >= threshold {
		ClearNotifyMark(key)
		return false
	}
	if userSetting.QuotaWarningEnabled != nil && !*userSetting.QuotaWarningEnabled {
		ClearNotifyMark(key)
		return false
	}
	if model.NormalizeAllocationMode(user.AllocationMode) == model.AllocationModeInherit {
		ClearNotifyMark(key)
		return false
	}
	if !MarkNotifyOnce(key, BalanceAlertScanTTL()) {
		return false
	}

	lang := userSetting.Language
	prompt := i18n.Translate(lang, i18n.MsgNotifyQuotaLowTitle)
	content, values := quotaNotifyContent(lang, userSetting.NotifyType, prompt, logger.FormatQuota(user.Quota))
	if err := NotifyUser(user.Id, user.Email, userSetting, dto.NewNotify(dto.NotifyTypeQuotaExceed, prompt, content, values)); err != nil {
		ClearNotifyMark(key)
		common.SysError(common.LogText("failed to send low-balance scan notice to user %d: %s", user.Id, err.Error()))
		return false
	}
	return true
}
