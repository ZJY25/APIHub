package service

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/bytedance/gopkg/util/gopool"
)

const (
	defaultExchangeRateSourceURL = "https://api.frankfurter.app/latest?from=USD&to=CNY"
	exchangeRateRequestTimeout   = 10 * time.Second
	exchangeRateAutoSyncPeriod   = 24 * time.Hour
	exchangeRateAutoSyncTick     = time.Hour
)

var (
	exchangeRateHTTPClient = &http.Client{Timeout: exchangeRateRequestTimeout}
	exchangeRateSyncOnce   sync.Once
)

type frankfurterRateResponse struct {
	Rates map[string]float64 `json:"rates"`
}

func parseFrankfurterRate(body io.Reader) (float64, error) {
	var payload frankfurterRateResponse
	if err := common.DecodeJson(body, &payload); err != nil {
		return 0, fmt.Errorf("parse exchange rate response: %w", err)
	}
	rate := payload.Rates["CNY"]
	if rate <= 0 {
		return 0, fmt.Errorf("exchange rate response does not contain a positive CNY rate")
	}
	return rate, nil
}

func fetchUSDCNYRate(ctx context.Context) (float64, error) {
	sourceURL := common.GetEnvOrDefaultString("EXCHANGE_RATE_SOURCE_URL", defaultExchangeRateSourceURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return 0, err
	}
	resp, err := exchangeRateHTTPClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("exchange rate source returned HTTP %d", resp.StatusCode)
	}
	return parseFrankfurterRate(resp.Body)
}

// SyncExchangeRateFromSource fetches the current USD/CNY rate and stores it as
// the site display rate. Price, the recharge price, is intentionally untouched:
// changing it would change what users are actually charged.
func SyncExchangeRateFromSource(ctx context.Context) (float64, error) {
	rate, err := fetchUSDCNYRate(ctx)
	if err != nil {
		return 0, err
	}
	rate = math.Round(rate*10000) / 10000
	if err := model.UpdateOption("USDExchangeRate", strconv.FormatFloat(rate, 'f', -1, 64)); err != nil {
		return 0, err
	}
	if err := model.UpdateOption(operation_setting.ExchangeRateLastSyncAtKey, strconv.FormatInt(time.Now().Unix(), 10)); err != nil {
		common.SysError(common.LogText("failed to store exchange rate sync time: %s", err.Error()))
	}
	return rate, nil
}

func StartExchangeRateAutoSyncTask() {
	exchangeRateSyncOnce.Do(func() {
		if !common.IsMasterNode {
			return
		}

		gopool.Go(func() {
			ticker := time.NewTicker(exchangeRateAutoSyncTick)
			defer ticker.Stop()

			runExchangeRateAutoSyncOnce()
			for range ticker.C {
				runExchangeRateAutoSyncOnce()
			}
		})
	})
}

func runExchangeRateAutoSyncOnce() {
	setting := operation_setting.GetExchangeRateSetting()
	if !setting.AutoSyncEnabled {
		return
	}
	if setting.LastSyncAt > 0 && time.Since(time.Unix(setting.LastSyncAt, 0)) < exchangeRateAutoSyncPeriod {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), exchangeRateRequestTimeout)
	defer cancel()

	rate, err := SyncExchangeRateFromSource(ctx)
	if err != nil {
		common.SysError(common.LogText("failed to sync exchange rate: %s", err.Error()))
		return
	}
	common.SysLog(common.LogText("exchange rate synced: 1 USD = %s CNY", strconv.FormatFloat(rate, 'f', -1, 64)))
}
