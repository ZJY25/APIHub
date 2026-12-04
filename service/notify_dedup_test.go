package service

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMarkNotifyOnceDedupsWithinWindow(t *testing.T) {
	savedRedisEnabled := common.RedisEnabled
	common.RedisEnabled = false
	key := "test:notify_dedup"
	t.Cleanup(func() {
		common.RedisEnabled = savedRedisEnabled
		ClearNotifyMark(key)
	})

	require.True(t, MarkNotifyOnce(key, time.Minute))
	assert.False(t, MarkNotifyOnce(key, time.Minute), "a second mark in the same window must be suppressed")

	require.True(t, ClearNotifyMark(key))
	assert.True(t, MarkNotifyOnce(key, time.Minute), "clearing the mark allows a later alert")
}
