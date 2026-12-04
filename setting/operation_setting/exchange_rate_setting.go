package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

const (
	// ExchangeRateAutoSyncEnabledKey controls whether the USD/CNY display rate
	// is refreshed automatically once a day.
	ExchangeRateAutoSyncEnabledKey = "exchange_rate_setting.auto_sync_enabled"
	// ExchangeRateLastSyncAtKey stores the last successful refresh time in Unix
	// seconds so restarts and multiple instances do not refetch immediately.
	ExchangeRateLastSyncAtKey = "exchange_rate_setting.last_sync_at"
)

type ExchangeRateSetting struct {
	AutoSyncEnabled bool  `json:"auto_sync_enabled"`
	LastSyncAt      int64 `json:"last_sync_at"`
}

var exchangeRateSetting = ExchangeRateSetting{
	AutoSyncEnabled: true,
}

func init() {
	config.GlobalConfig.Register("exchange_rate_setting", &exchangeRateSetting)
}

func GetExchangeRateSetting() *ExchangeRateSetting {
	return &exchangeRateSetting
}
