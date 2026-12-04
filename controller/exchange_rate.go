package controller

import (
	"context"
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

// SyncExchangeRate refreshes the USD/CNY display rate from the configured
// upstream source and persists it as the USDExchangeRate option.
func SyncExchangeRate(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()

	rate, err := service.SyncExchangeRateFromSource(ctx)
	if err != nil {
		common.SysError(common.LogText("failed to fetch exchange rate: %s", err.Error()))
		common.ApiError(c, common.NewMessage("Failed to fetch the exchange rate"))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"usd_exchange_rate": rate,
		},
	})
}
