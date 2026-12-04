package controller

import (
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetDeepSeekBalanceCNY(t *testing.T) {
	tests := []struct {
		name            string
		responseJSON    string
		usdExchangeRate float64
		want            float64
		wantErrContains string
	}{
		{
			name:            "prefers USD when USD precedes CNY",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"12.50"},{"currency":"CNY","total_balance":"73.00"}]}`,
			usdExchangeRate: 7.3,
			want:            91.25,
		},
		{
			name:            "prefers USD when CNY precedes USD",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"73.00"},{"currency":"USD","total_balance":"12.50"}]}`,
			usdExchangeRate: 7.3,
			want:            91.25,
		},
		{
			name:            "returns CNY unchanged when USD is absent",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"73.00"}]}`,
			usdExchangeRate: 7.3,
			want:            73,
		},
		{
			name:            "uses CNY when USD balance is zero",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"0.00"},{"currency":"CNY","total_balance":"73.00"}]}`,
			usdExchangeRate: 7.3,
			want:            73,
		},
		{
			name:            "uses CNY when zero USD follows CNY",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"73.00"},{"currency":"USD","total_balance":"0.00"}]}`,
			usdExchangeRate: 7.3,
			want:            73,
		},
		{
			name:            "returns zero when USD balance is zero and CNY is absent",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"0.00"}]}`,
			usdExchangeRate: 7.3,
			want:            0,
		},
		{
			name:            "returns error when USD and CNY are absent",
			responseJSON:    `{"balance_infos":[{"currency":"EUR","total_balance":"10.00"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "currency USD or CNY not found",
		},
		{
			name:            "returns USD parse error instead of falling back to CNY",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"invalid"},{"currency":"CNY","total_balance":"73.00"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "invalid syntax",
		},
		{
			name:            "rejects NaN USD balance",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"NaN"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "USD balance must be finite",
		},
		{
			name:            "rejects negative USD balance",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"-1.00"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "USD balance must be non-negative",
		},
		{
			name:            "rejects positive infinity CNY balance",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"+Inf"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "CNY balance must be finite",
		},
		{
			name:            "rejects negative CNY balance",
			responseJSON:    `{"balance_infos":[{"currency":"CNY","total_balance":"-7.30"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "CNY balance must be non-negative",
		},
		{
			name:            "returns error for non-positive exchange rate with a USD wallet",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"1.00"},{"currency":"CNY","total_balance":"73.00"}]}`,
			usdExchangeRate: 0,
			wantErrContains: "USD exchange rate must be greater than zero",
		},
		{
			name:            "rejects NaN exchange rate with a USD wallet",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"1.00"}]}`,
			usdExchangeRate: math.NaN(),
			wantErrContains: "USD exchange rate must be finite",
		},
		{
			name:            "rejects positive infinity exchange rate with a USD wallet",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"1.00"}]}`,
			usdExchangeRate: math.Inf(1),
			wantErrContains: "USD exchange rate must be finite",
		},
		{
			name:            "rejects USD conversion overflow",
			responseJSON:    `{"balance_infos":[{"currency":"USD","total_balance":"1.7976931348623157e+308"}]}`,
			usdExchangeRate: 7.3,
			wantErrContains: "converted CNY balance must be finite",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var response DeepSeekUsageResponse
			require.NoError(t, common.Unmarshal([]byte(test.responseJSON), &response))

			balance, err := getDeepSeekBalanceCNY(response, test.usdExchangeRate)
			if test.wantErrContains != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), test.wantErrContains)
				return
			}

			require.NoError(t, err)
			assert.InDelta(t, test.want, balance, 1e-12)
		})
	}
}

func TestRootWalletQuotaFromChannelBalances(t *testing.T) {
	savedQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = savedQuotaPerUnit })
	savedRate := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7.3
	t.Cleanup(func() { operation_setting.USDExchangeRate = savedRate })

	quota, total, count, err := rootWalletQuotaFromChannelBalances([]model.Channel{
		{Balance: 10.25},
		{Balance: 5.75},
		{Balance: -3},
		{Balance: math.NaN()},
		{Balance: 7, ChannelInfo: model.ChannelInfo{IsMultiKey: true}},
	})
	require.NoError(t, err)
	assert.InDelta(t, 16, total, 1e-9)
	assert.Equal(t, 2, count)
	// 16 CNY / 7.3 CNY per USD * 500000 quota per USD, rounded to an integer.
	assert.Equal(t, 1_095_890, quota)

	_, _, _, err = rootWalletQuotaFromChannelBalances([]model.Channel{{Balance: -1}})
	require.EqualError(t, err, "no valid channel balance available")
}

func TestSyncRootWalletFromChannelBalance(t *testing.T) {
	setupSub2APIBalanceTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.User{}))

	savedQuotaPerUnit := common.QuotaPerUnit
	common.QuotaPerUnit = 500000
	t.Cleanup(func() { common.QuotaPerUnit = savedQuotaPerUnit })
	savedRate := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7.3
	t.Cleanup(func() { operation_setting.USDExchangeRate = savedRate })
	savedRedisEnabled := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = savedRedisEnabled })

	root := model.User{
		Username: "root-balance-sync",
		Role:     common.RoleRootUser,
		Status:   common.UserStatusEnabled,
		Quota:    123,
		AffCode:  "root-balance-sync",
	}
	require.NoError(t, model.DB.Create(&root).Error)

	now := common.GetTimestamp()
	channels := []model.Channel{
		{Name: "enabled-a", Status: common.ChannelStatusEnabled, Balance: 10.25, BalanceUpdatedTime: now},
		{Name: "enabled-b", Status: common.ChannelStatusEnabled, Balance: 5.75, BalanceUpdatedTime: now},
		{Name: "disabled", Status: common.ChannelStatusManuallyDisabled, Balance: 100, BalanceUpdatedTime: now},
		{Name: "stale", Status: common.ChannelStatusEnabled, Balance: 50, BalanceUpdatedTime: now - rootWalletSyncWindowSeconds - 1},
		{Name: "negative", Status: common.ChannelStatusEnabled, Balance: -3, BalanceUpdatedTime: now},
		{Name: "multi-key", Status: common.ChannelStatusEnabled, Balance: 7, BalanceUpdatedTime: now, ChannelInfo: model.ChannelInfo{IsMultiKey: true}},
	}
	for i := range channels {
		require.NoError(t, model.DB.Create(&channels[i]).Error)
	}

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/channel/balance/sync_root", nil)
	c.Set("id", root.Id)
	c.Set("role", common.RoleRootUser)
	c.Set("username", root.Username)
	SyncRootWalletFromChannelBalance(c)

	require.Equal(t, http.StatusOK, recorder.Code)
	var updated model.User
	require.NoError(t, model.DB.First(&updated, root.Id).Error)
	assert.Equal(t, 1_095_890, updated.Quota)
	assert.Contains(t, recorder.Body.String(), `"channel_count":2`)
	assert.Contains(t, recorder.Body.String(), `"total_balance":16`)
}

func TestUpdateChannelNewAPIBalanceUsesTheSmallerRemainingQuota(t *testing.T) {
	savedRate := operation_setting.USDExchangeRate
	operation_setting.USDExchangeRate = 7.3
	t.Cleanup(func() { operation_setting.USDExchangeRate = savedRate })
	for _, tc := range []struct {
		name    string
		usage   string
		want    float64
		wantErr string
	}{
		{name: "user quota below the key quota", usage: `{"code":true,"data":{"total_available":2000000,"unlimited_quota":false,"user_quota":{"total_available":500000}}}`, want: 3.65},
		{name: "key quota below the user quota", usage: `{"code":true,"data":{"total_available":500000,"unlimited_quota":false,"user_quota":{"total_available":2000000}}}`, want: 3.65},
		{name: "unlimited key uses the user quota", usage: `{"code":true,"data":{"total_available":0,"unlimited_quota":true,"user_quota":{"total_available":3000000}}}`, want: 21.9},
		{name: "key quota alone without user quota", usage: `{"code":true,"data":{"total_available":1500000,"unlimited_quota":false}}`, want: 10.95},
		{name: "unlimited key without user quota", usage: `{"code":true,"data":{"total_available":0,"unlimited_quota":true}}`, wantErr: "Allow querying user quota"},
		{name: "upstream rejects the key", usage: `{"success":false,"message":"invalid token"}`, wantErr: "invalid token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupSub2APIBalanceTest(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/usage/token/":
					assert.Equal(t, "Bearer sk-upstream", r.Header.Get("Authorization"))
					_, _ = w.Write([]byte(tc.usage))
				case "/api/status":
					assert.Empty(t, r.Header.Get("Authorization"), "the key is not sent to the public status endpoint")
					_, _ = w.Write([]byte(`{"success":true,"data":{"quota_per_unit":1000000}}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			baseURL := server.URL + "/"
			channel := &model.Channel{Type: constant.ChannelTypeNewAPI, BaseURL: &baseURL, Key: "sk-upstream", Name: "new-api-upstream"}
			require.NoError(t, model.DB.Create(channel).Error)

			result, err := updateChannelBalance(channel)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.InDelta(t, tc.want, result.Balance, 1e-9)
			assert.InDelta(t, tc.want, channel.Balance, 1e-9)
		})
	}
}
