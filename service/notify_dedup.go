package service

import (
	"context"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// notifyDedupStore backs MarkNotifyOnce when Redis is disabled. Entries carry
// an expiry and are replaced lazily, so the map stays bounded by the number of
// users and channels.
var notifyDedupStore sync.Map

type notifyDedupEntry struct {
	ExpiresAt time.Time
}

const notifyDedupRedisPrefix = "notify_dedup:"

// MarkNotifyOnce records key for ttl and reports whether it was newly marked.
// false means the key is still inside its window, so the caller should skip the
// duplicate notification. Redis is preferred so multiple nodes agree.
func MarkNotifyOnce(key string, ttl time.Duration) bool {
	if common.RedisEnabled && common.RDB != nil {
		marked, err := common.RDB.SetNX(context.Background(), notifyDedupRedisPrefix+key, "1", ttl).Result()
		if err != nil {
			common.SysLog(common.LogText("failed to mark notification dedup key %s: %s", key, err.Error()))
			return true
		}
		return marked
	}

	now := time.Now()
	if value, ok := notifyDedupStore.Load(key); ok {
		if entry, valid := value.(notifyDedupEntry); valid && entry.ExpiresAt.After(now) {
			return false
		}
	}
	notifyDedupStore.Store(key, notifyDedupEntry{ExpiresAt: now.Add(ttl)})
	return true
}

// ClearNotifyMark removes a dedup key so the next drop below the threshold
// notifies again. It reports whether a mark existed.
func ClearNotifyMark(key string) bool {
	if common.RedisEnabled && common.RDB != nil {
		removed, err := common.RDB.Del(context.Background(), notifyDedupRedisPrefix+key).Result()
		if err != nil {
			common.SysLog(common.LogText("failed to clear notification dedup key %s: %s", key, err.Error()))
			return false
		}
		return removed > 0
	}
	_, existed := notifyDedupStore.LoadAndDelete(key)
	return existed
}

// BalanceAlertScanTTL is the dedup window for balance alerts: one scan interval.
func BalanceAlertScanTTL() time.Duration {
	hours := common.BalanceAlertScanIntervalHours
	if hours < 1 {
		hours = 24
	}
	return time.Duration(hours) * time.Hour
}
