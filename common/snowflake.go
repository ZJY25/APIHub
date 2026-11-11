package common

import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"
)

// Snowflake layout: 41-bit millisecond timestamp, 10-bit node, 12-bit sequence.
// One node can generate 4096 ids per millisecond.
const (
	// snowflakeEpoch is 2024-01-01T00:00:00Z in milliseconds.
	snowflakeEpoch int64 = 1704067200000

	snowflakeNodeBits     uint8 = 10
	snowflakeSequenceBits uint8 = 12

	snowflakeMaxNodeID   int64 = 1<<snowflakeNodeBits - 1
	snowflakeMaxSequence int64 = 1<<snowflakeSequenceBits - 1

	snowflakeNodeShift      = snowflakeSequenceBits
	snowflakeTimestampShift = snowflakeSequenceBits + snowflakeNodeBits

	// snowflakeMaxClockBackoff is how long generation waits after the wall
	// clock moves backwards before reporting an error.
	snowflakeMaxClockBackoff = 5 * time.Second
)

type snowflakeGenerator struct {
	mu            sync.Mutex
	nodeID        int64
	lastTimestamp int64
	sequence      int64
}

var (
	userIDGenerator   *snowflakeGenerator
	snowflakeOnce     sync.Once
	snowflakeInitErr  error
)

// SnowflakeNodeID is the configured node id of this process.
func SnowflakeNodeID() int64 {
	if userIDGenerator == nil {
		return 0
	}
	return userIDGenerator.nodeID
}

// InitSnowflake prepares the user id generator. Multi-node deployments must
// give every instance a distinct SNOWFLAKE_NODE_ID, otherwise two nodes can
// produce the same id. It is safe to call more than once; the configuration is
// read on the first call.
func InitSnowflake() error {
	snowflakeOnce.Do(func() {
		snowflakeInitErr = initSnowflakeGenerator()
	})
	return snowflakeInitErr
}

func initSnowflakeGenerator() error {
	// Snowflake ids exceed 32-bit int. Every supported build target is 64-bit,
	// but refuse to start rather than silently truncate user ids.
	if strconv.IntSize < 64 {
		return fmt.Errorf("snowflake user ids require a 64-bit build, got %d-bit int", strconv.IntSize)
	}

	nodeID := int64(0)
	if raw := os.Getenv("SNOWFLAKE_NODE_ID"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed < 0 || parsed > snowflakeMaxNodeID {
			return fmt.Errorf("SNOWFLAKE_NODE_ID must be an integer between 0 and %d, got %q", snowflakeMaxNodeID, raw)
		}
		nodeID = parsed
	}

	userIDGenerator = &snowflakeGenerator{nodeID: nodeID}
	return nil
}

// NewUserID returns the next user id. Callers do not need to initialize the
// generator first; the environment is read on the first call.
func NewUserID() (int64, error) {
	if err := InitSnowflake(); err != nil {
		return 0, err
	}
	return userIDGenerator.next()
}

func (g *snowflakeGenerator) next() (int64, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now().UnixMilli()
	if now < g.lastTimestamp {
		deadline := time.Now().Add(snowflakeMaxClockBackoff)
		for now < g.lastTimestamp {
			if time.Now().After(deadline) {
				return 0, fmt.Errorf("system clock moved backwards by %dms", g.lastTimestamp-now)
			}
			time.Sleep(time.Millisecond)
			now = time.Now().UnixMilli()
		}
	}

	if now == g.lastTimestamp {
		g.sequence = (g.sequence + 1) & snowflakeMaxSequence
		if g.sequence == 0 {
			// Sequence exhausted in this millisecond: wait for the next one.
			for now <= g.lastTimestamp {
				time.Sleep(100 * time.Microsecond)
				now = time.Now().UnixMilli()
			}
		}
	} else {
		g.sequence = 0
	}

	g.lastTimestamp = now
	id := ((now - snowflakeEpoch) << snowflakeTimestampShift) |
		(g.nodeID << snowflakeNodeShift) |
		g.sequence
	return id, nil
}
