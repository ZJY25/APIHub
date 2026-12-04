package controller

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
)

// channelBalanceAlertRow is one channel reported in the aggregated alert mail.
type channelBalanceAlertRow struct {
	channel *model.Channel
}

// runChannelBalanceAlertScan refreshes stale channel balances, reports the ones
// below the CNY alert threshold to channel watchers, and only then disables
// channels whose balance is used up. The order keeps a channel that ran dry in
// this pass inside the alert instead of being hidden by the disable step.
func runChannelBalanceAlertScan(ctx context.Context, report func(processed, total int)) (map[string]any, error) {
	summary := map[string]any{
		"enabled":   common.ChannelBalanceAlertEnabled,
		"checked":   0,
		"alerted":   0,
		"sent":      0,
		"threshold": common.ChannelBalanceAlertThreshold,
	}
	if !common.ChannelBalanceAlertEnabled {
		return summary, nil
	}

	channels, err := model.GetAllChannels(0, 0, true, false)
	if err != nil {
		return summary, err
	}
	total := len(channels)
	if report != nil {
		report(0, total)
	}

	threshold := common.ChannelBalanceAlertThreshold
	cutoff := common.GetTimestamp() - rootWalletSyncWindowSeconds
	ttl := service.BalanceAlertScanTTL()

	checked := 0
	rows := make([]channelBalanceAlertRow, 0)
	disableCandidates := make([]*model.Channel, 0)
	for _, channel := range channels {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		checked++
		if report != nil {
			report(checked, total)
		}
		if channel.Status != common.ChannelStatusEnabled || channel.ChannelInfo.IsMultiKey {
			continue
		}

		fresh := channel.BalanceUpdatedTime >= cutoff
		if !fresh {
			result, refreshErr := updateChannelBalance(channel)
			if refreshErr == nil && result.RawResponse == "" && result.Balance <= 0 {
				disableCandidates = append(disableCandidates, channel)
			}
			time.Sleep(common.RequestInterval)
			fresh = channel.BalanceUpdatedTime >= cutoff
		}
		// A stale or failed balance query would produce a false alert, so it is
		// skipped until the next successful refresh.
		if !fresh {
			continue
		}

		balance := channel.Balance
		if math.IsNaN(balance) || math.IsInf(balance, 0) {
			continue
		}
		key := fmt.Sprintf("channel_balance_alert:%d", channel.Id)
		if balance >= threshold {
			if service.ClearNotifyMark(key) {
				common.SysLog(common.LogText("channel %d balance recovered above the alert threshold: %.2f CNY", channel.Id, balance))
			}
			continue
		}
		if !service.MarkNotifyOnce(key, ttl) {
			continue
		}
		rows = append(rows, channelBalanceAlertRow{channel: channel})
	}

	summary["checked"] = checked
	summary["alerted"] = len(rows)
	if len(rows) > 0 {
		sent := service.NotifyChannelWatchers(dto.NotifyTypeChannelUpdate, func(lang string) (string, string) {
			return renderChannelBalanceAlert(lang, rows, threshold)
		})
		summary["sent"] = sent
		if sent == 0 {
			// Nobody could receive the mail; release the marks so the next run
			// retries instead of silently dropping the alert.
			for _, row := range rows {
				service.ClearNotifyMark(fmt.Sprintf("channel_balance_alert:%d", row.channel.Id))
			}
		}
	}

	for _, channel := range disableCandidates {
		service.DisableChannel(*types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey, "", channel.GetAutoBan()), "Insufficient balance")
	}
	return summary, nil
}

// renderChannelBalanceAlert builds the aggregated subject and HTML body in the
// recipient's language.
func renderChannelBalanceAlert(lang string, rows []channelBalanceAlertRow, threshold float64) (string, string) {
	subject := i18n.Translate(lang, i18n.MsgChannelBalanceAlertSubject, map[string]any{"Count": len(rows)})
	content := i18n.Translate(lang, i18n.MsgChannelBalanceAlertHeader, map[string]any{
		"Threshold": fmt.Sprintf("%.2f", threshold),
	})
	content += "<ul>"
	for _, row := range rows {
		content += "<li>" + i18n.Translate(lang, i18n.MsgChannelBalanceAlertRow, map[string]any{
			"Name":      row.channel.Name,
			"Id":        row.channel.Id,
			"Balance":   fmt.Sprintf("%.2f", row.channel.Balance),
			"UpdatedAt": time.Unix(row.channel.BalanceUpdatedTime, 0).Format("2006-01-02 15:04"),
		}) + "</li>"
	}
	content += "</ul>" + i18n.Translate(lang, i18n.MsgChannelBalanceAlertFooter)
	return subject, content
}
