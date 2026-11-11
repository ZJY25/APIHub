package model

import (
	"context"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

const (
	userSnowflakeMigrationDoneKey    = "UserSnowflakeIDMigratedV1"
	userSnowflakeMigrationPendingKey = "UserSnowflakeIDMigrationMapV1"
	userIDRemapBatchSize             = 200
)

type userIDPair struct {
	OldID int `json:"old_id"`
	NewID int `json:"new_id"`
}

type userIDRemapTarget struct {
	model   any
	columns []string
}

// userIDRemapTargets lists every business table that stores a user id. Logs and
// audit records are handled separately because they may live in another
// database.
var userIDRemapTargets = []userIDRemapTarget{
	{&Token{}, []string{"user_id"}},
	{&TopUp{}, []string{"user_id"}},
	{&Redemption{}, []string{"user_id", "used_user_id"}},
	{&Task{}, []string{"user_id"}},
	{&Midjourney{}, []string{"user_id"}},
	{&Checkin{}, []string{"user_id"}},
	{&TwoFA{}, []string{"user_id"}},
	{&TwoFABackupCode{}, []string{"user_id"}},
	{&UserRole{}, []string{"user_id"}},
	{&UserOAuthBinding{}, []string{"user_id"}},
	{&UserAccessToken{}, []string{"user_id"}},
	{&UserSession{}, []string{"user_id"}},
	{&PasskeyCredential{}, []string{"user_id"}},
	{&AuthFlow{}, []string{"user_id"}},
	{&ExternalIdentityClaim{}, []string{"user_id"}},
	{&ProjectMember{}, []string{"user_id"}},
	{&QuotaAllocation{}, []string{"user_id", "operator_id"}},
	{&Project{}, []string{"owner_user_id"}},
	{&SubscriptionOrder{}, []string{"user_id"}},
	{&UserSubscription{}, []string{"user_id"}},
	{&SubscriptionPreConsumeRecord{}, []string{"user_id"}},
}

// MigrateUserIDsToSnowflake rewrites every existing user id to a snowflake id
// and cascades the new ids to all referencing tables. It runs once on the
// master node; the pending mapping is persisted so an interrupted run can
// resume without generating a second set of ids.
func MigrateUserIDsToSnowflake() error {
	return migrateUserIDsToSnowflake(DB, LOG_DB)
}

func migrateUserIDsToSnowflake(db *gorm.DB, logDB *gorm.DB) error {
	if db == nil {
		return nil
	}
	if !db.Migrator().HasTable(&User{}) {
		return nil
	}
	if optionValueEquals(db, userSnowflakeMigrationDoneKey, "1") {
		return nil
	}

	pairs, err := loadOrCreateUserIDSnowflakeMapping(db)
	if err != nil {
		return err
	}
	if len(pairs) == 0 {
		return setUserIDMigrationOption(db, userSnowflakeMigrationDoneKey, "1")
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		// Users first: the primary key changes, inviter_id still points at the
		// old values and is rewritten explicitly.
		if err := remapUserIDColumn(tx, "users", "id", pairs); err != nil {
			return err
		}
		if err := remapUserIDColumn(tx, "users", "inviter_id", pairs); err != nil {
			return err
		}
		for _, target := range userIDRemapTargets {
			table, err := tableNameFor(tx, target.model)
			if err != nil {
				return err
			}
			if !tx.Migrator().HasTable(table) {
				continue
			}
			for _, column := range target.columns {
				if err := remapUserIDColumn(tx, table, column, pairs); err != nil {
					return err
				}
			}
		}
		// Log tables normally live in the log database, but deployments without
		// a separate log database keep them here.
		for _, table := range []string{"logs", "audit_logs"} {
			if !tx.Migrator().HasTable(table) {
				continue
			}
			if err := remapUserIDColumn(tx, table, "user_id", pairs); err != nil {
				return err
			}
		}
		// Aggregated dashboard rows use an explicit table name.
		if tx.Migrator().HasTable("quota_data") {
			if err := remapUserIDColumn(tx, "quota_data", "user_id", pairs); err != nil {
				return err
			}
		}
		return remapCasbinUserSubjects(tx, pairs)
	})
	if err != nil {
		return fmt.Errorf("migrate user ids to snowflake: %w", err)
	}

	// Historical logs may live in a separate SQL database or ClickHouse. They
	// are best-effort: failing to rewrite them must not roll back the applied
	// user id migration.
	if err := remapLogDatabaseUserIDs(logDB, pairs); err != nil {
		common.SysError(common.LogText("failed to remap log database user ids: %s", err.Error()))
	}

	if err := deleteUserIDMigrationOption(db, userSnowflakeMigrationPendingKey); err != nil {
		common.SysError(common.LogText("failed to clear user id migration mapping: %s", err.Error()))
	}
	if err := setUserIDMigrationOption(db, userSnowflakeMigrationDoneKey, "1"); err != nil {
		return err
	}
	common.SysLog(common.LogText("migrated %d user ids to snowflake ids", len(pairs)))
	clearUserIdentityCaches()
	return nil
}

func loadOrCreateUserIDSnowflakeMapping(db *gorm.DB) ([]userIDPair, error) {
	if raw := getUserIDMigrationOption(db, userSnowflakeMigrationPendingKey); raw != "" {
		var pairs []userIDPair
		if err := common.UnmarshalJsonStr(raw, &pairs); err != nil {
			return nil, fmt.Errorf("parse pending user id mapping: %w", err)
		}
		if len(pairs) > 0 {
			return pairs, nil
		}
	}

	var oldIDs []int
	if err := db.Unscoped().Model(&User{}).Order("id asc").Pluck("id", &oldIDs).Error; err != nil {
		return nil, fmt.Errorf("load user ids: %w", err)
	}
	if len(oldIDs) == 0 {
		return nil, nil
	}

	pairs := make([]userIDPair, 0, len(oldIDs))
	seen := make(map[int]struct{}, len(oldIDs))
	for _, oldID := range oldIDs {
		if oldID <= 0 {
			continue
		}
		newID, err := common.NewUserID()
		if err != nil {
			return nil, err
		}
		if _, exists := seen[int(newID)]; exists {
			return nil, fmt.Errorf("snowflake generator produced a duplicate user id")
		}
		seen[int(newID)] = struct{}{}
		pairs = append(pairs, userIDPair{OldID: oldID, NewID: int(newID)})
	}

	data, err := common.Marshal(pairs)
	if err != nil {
		return nil, err
	}
	if err := setUserIDMigrationOption(db, userSnowflakeMigrationPendingKey, string(data)); err != nil {
		return nil, err
	}
	return pairs, nil
}

func tableNameFor(db *gorm.DB, value any) (string, error) {
	statement := &gorm.Statement{DB: db}
	if err := statement.Parse(value); err != nil {
		return "", fmt.Errorf("resolve table name: %w", err)
	}
	return statement.Schema.Table, nil
}

// remapUserIDColumn rewrites one column in place. The SQL is built from
// internal table and column constants only; user data is always bound.
func remapUserIDColumn(db *gorm.DB, table, column string, pairs []userIDPair) error {
	for start := 0; start < len(pairs); start += userIDRemapBatchSize {
		end := min(start+userIDRemapBatchSize, len(pairs))
		batch := pairs[start:end]

		var query strings.Builder
		args := make([]any, 0, len(batch)*2+len(batch))
		query.WriteString("UPDATE ")
		query.WriteString(table)
		query.WriteString(" SET ")
		query.WriteString(column)
		query.WriteString(" = CASE ")
		query.WriteString(column)
		for _, pair := range batch {
			query.WriteString(" WHEN ? THEN ?")
			args = append(args, pair.OldID, pair.NewID)
		}
		query.WriteString(" END WHERE ")
		query.WriteString(column)
		query.WriteString(" IN (")
		for i, pair := range batch {
			if i > 0 {
				query.WriteString(",")
			}
			query.WriteString("?")
			args = append(args, pair.OldID)
		}
		query.WriteString(")")
		if err := db.Exec(query.String(), args...).Error; err != nil {
			return fmt.Errorf("remap %s.%s: %w", table, column, err)
		}
	}
	return nil
}

// remapCasbinUserSubjects rewrites user-scoped Casbin subjects, which embed the
// user id in the subject string.
func remapCasbinUserSubjects(db *gorm.DB, pairs []userIDPair) error {
	if !db.Migrator().HasTable("casbin_rule") {
		return nil
	}
	for start := 0; start < len(pairs); start += userIDRemapBatchSize {
		end := min(start+userIDRemapBatchSize, len(pairs))
		batch := pairs[start:end]

		var query strings.Builder
		args := make([]any, 0, len(batch)*2+len(batch))
		query.WriteString("UPDATE casbin_rule SET v0 = CASE v0")
		for _, pair := range batch {
			query.WriteString(" WHEN ? THEN ?")
			args = append(args, casbinUserSubject(pair.OldID), casbinUserSubject(pair.NewID))
		}
		query.WriteString(" END WHERE v0 IN (")
		for i, pair := range batch {
			if i > 0 {
				query.WriteString(",")
			}
			query.WriteString("?")
			args = append(args, casbinUserSubject(pair.OldID))
		}
		query.WriteString(")")
		if err := db.Exec(query.String(), args...).Error; err != nil {
			return fmt.Errorf("remap casbin user subjects: %w", err)
		}
	}
	return nil
}

func casbinUserSubject(userID int) string {
	return "user:" + fmt.Sprintf("%d", userID)
}

// remapLogDatabaseUserIDs rewrites usage logs and audit records. When the log
// database is the main database this is a no-op because those tables were
// already covered; ClickHouse needs its column widened and an async mutation.
func remapLogDatabaseUserIDs(logDB *gorm.DB, pairs []userIDPair) error {
	if logDB == nil {
		return nil
	}
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		if err := widenClickHouseUserIDColumn(logDB); err != nil {
			return err
		}
		if err := remapClickHouseUserIDColumn(logDB, "logs", pairs); err != nil {
			return err
		}
		if logDB.Migrator().HasTable("audit_logs") {
			return remapClickHouseUserIDColumn(logDB, "audit_logs", pairs)
		}
		return nil
	}
	if logDB == DB {
		return nil
	}
	if logDB.Migrator().HasTable("logs") {
		if err := remapUserIDColumn(logDB, "logs", "user_id", pairs); err != nil {
			return err
		}
	}
	if logDB.Migrator().HasTable("audit_logs") {
		if err := remapUserIDColumn(logDB, "audit_logs", "user_id", pairs); err != nil {
			return err
		}
	}
	return nil
}

func widenClickHouseUserIDColumn(logDB *gorm.DB) error {
	if !logDB.Migrator().HasTable("logs") {
		return nil
	}
	return logDB.Exec("ALTER TABLE logs MODIFY COLUMN user_id Int64").Error
}

func remapClickHouseUserIDColumn(logDB *gorm.DB, table string, pairs []userIDPair) error {
	for start := 0; start < len(pairs); start += userIDRemapBatchSize {
		end := min(start+userIDRemapBatchSize, len(pairs))
		batch := pairs[start:end]

		var query strings.Builder
		args := make([]any, 0, len(batch)*2+len(batch))
		query.WriteString("ALTER TABLE ")
		query.WriteString(table)
		query.WriteString(" UPDATE user_id = CASE user_id")
		for _, pair := range batch {
			query.WriteString(" WHEN ? THEN ?")
			args = append(args, pair.OldID, pair.NewID)
		}
		query.WriteString(" END WHERE user_id IN (")
		for i, pair := range batch {
			if i > 0 {
				query.WriteString(",")
			}
			query.WriteString("?")
			args = append(args, pair.OldID)
		}
		query.WriteString(") SETTINGS mutations_sync = 2")
		if err := logDB.Exec(query.String(), args...).Error; err != nil {
			return fmt.Errorf("remap clickhouse %s.user_id: %w", table, err)
		}
	}
	return nil
}

func getUserIDMigrationOption(db *gorm.DB, key string) string {
	var value string
	if err := db.Model(&Option{}).Select("value").Where(commonKeyCol+" = ?", key).Limit(1).Scan(&value).Error; err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func optionValueEquals(db *gorm.DB, key, expected string) bool {
	return getUserIDMigrationOption(db, key) == expected
}

func setUserIDMigrationOption(db *gorm.DB, key, value string) error {
	option := Option{Key: key}
	if err := db.Where(commonKeyCol+" = ?", key).FirstOrCreate(&option, Option{Key: key}).Error; err != nil {
		return err
	}
	return db.Model(&Option{}).Where(commonKeyCol+" = ?", key).Update("value", value).Error
}

func deleteUserIDMigrationOption(db *gorm.DB, key string) error {
	return db.Where(commonKeyCol+" = ?", key).Delete(&Option{}).Error
}

// clearUserIdentityCaches drops cached user and token snapshots that still
// carry the previous user ids. New keys are populated on demand.
func clearUserIdentityCaches() {
	if !common.RedisEnabled || common.RDB == nil {
		return
	}
	ctx := context.Background()
	for _, pattern := range []string{"user:*", "token:*", "auth:user:*"} {
		cursor := uint64(0)
		for {
			keys, next, err := common.RDB.Scan(ctx, cursor, pattern, 500).Result()
			if err != nil {
				common.SysError(common.LogText("failed to scan redis keys %s: %s", pattern, err.Error()))
				break
			}
			if len(keys) > 0 {
				if err := common.RDB.Del(ctx, keys...).Err(); err != nil {
					common.SysError(common.LogText("failed to clear redis keys %s: %s", pattern, err.Error()))
				}
			}
			cursor = next
			if cursor == 0 {
				break
			}
		}
	}
}
