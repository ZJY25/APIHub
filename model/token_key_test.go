package model

import (
	"os"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type storedTokenRow struct {
	Key     string
	KeyHash *string
}

// prepareTokenKeyDB swaps the package database for one with a freshly migrated
// tokens table and keeps column quoting in sync with the tested dialect.
func prepareTokenKeyDB(t *testing.T, dialector gorm.Dialector, dbType common.DatabaseType) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(dialector, &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.Migrator().DropTable("tokens"))
	require.NoError(t, db.AutoMigrate(&Token{}))

	previousDB := DB
	previousType := common.MainDatabaseType()
	DB = db
	common.SetMainDatabaseType(dbType)
	initCol()
	t.Cleanup(func() {
		DB = previousDB
		common.SetMainDatabaseType(previousType)
		initCol()
	})
	return db
}

func withTokenCryptoSecret(t *testing.T) {
	t.Helper()
	previous := common.CryptoSecret
	common.CryptoSecret = "token-key-test-secret"
	t.Cleanup(func() { common.CryptoSecret = previous })
}

// storedTokenRowOf reads the raw column values, bypassing the decryption hook.
func storedTokenRowOf(t *testing.T, db *gorm.DB, id int) storedTokenRow {
	t.Helper()
	var row storedTokenRow
	require.NoError(t, db.Table("tokens").Select(commonKeyCol+", key_hash").Where("id = ?", id).Scan(&row).Error)
	return row
}

func TestTokenKeyStoredEncryptedAtRest(t *testing.T) {
	withTokenCryptoSecret(t)

	db := prepareTokenKeyDB(t, sqlite.Open("file:token_key_at_rest?mode=memory&cache=shared"), common.DatabaseTypeSQLite)

	token := Token{UserId: 1, Name: "primary", Key: "plainTokenKeyAtRest"}
	require.NoError(t, db.Create(&token).Error)
	assert.Equal(t, "plainTokenKeyAtRest", token.Key, "in-memory token keeps the plaintext key")

	row := storedTokenRowOf(t, db, token.Id)
	assert.True(t, common.IsEncryptedStoredSecret(row.Key))
	assert.NotContains(t, row.Key, "plainTokenKeyAtRest")
	require.NotNil(t, row.KeyHash)
	assert.Equal(t, common.GenerateHMAC("plainTokenKeyAtRest"), *row.KeyHash)

	loaded, err := GetTokenByKey("plainTokenKeyAtRest", true)
	require.NoError(t, err)
	assert.Equal(t, token.Id, loaded.Id)
	assert.Equal(t, "plainTokenKeyAtRest", loaded.Key)

	keys, err := GetTokenKeysByIds([]int{token.Id}, 1)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, "plainTokenKeyAtRest", keys[0].GetFullKey())

	found, total, err := SearchUserTokens(1, "", "sk-plainTokenKeyAtRest", 0, 10)
	require.NoError(t, err)
	assert.EqualValues(t, 1, total)
	require.Len(t, found, 1)
	assert.Equal(t, token.Id, found[0].Id)

	_, _, err = SearchUserTokens(1, "", "sk-%", 0, 10)
	require.Error(t, err, "key search must reject wildcards now that keys are encrypted")
}

func TestEncryptLegacyTokenKeysBackfillsHashAndIsIdempotent(t *testing.T) {
	withTokenCryptoSecret(t)

	db := prepareTokenKeyDB(t, sqlite.Open("file:token_key_migration?mode=memory&cache=shared"), common.DatabaseTypeSQLite)

	require.NoError(t, db.Exec("INSERT INTO tokens (user_id, name, "+commonKeyCol+") VALUES (?, ?, ?)",
		1, "legacy", "legacy-plaintext-key").Error)
	var legacyId int
	require.NoError(t, db.Table("tokens").Select("id").Where("name = ?", "legacy").Scan(&legacyId).Error)
	assert.Equal(t, "legacy-plaintext-key", storedTokenRowOf(t, db, legacyId).Key)

	require.NoError(t, EncryptLegacyTokenKeys())
	row := storedTokenRowOf(t, db, legacyId)
	require.True(t, common.IsEncryptedStoredSecret(row.Key))
	require.NotNil(t, row.KeyHash)
	assert.Equal(t, common.GenerateHMAC("legacy-plaintext-key"), *row.KeyHash)

	// A second run must not re-encrypt or rewrite the row.
	require.NoError(t, EncryptLegacyTokenKeys())
	assert.Equal(t, row.Key, storedTokenRowOf(t, db, legacyId).Key)

	loaded, err := GetTokenByKey("legacy-plaintext-key", true)
	require.NoError(t, err)
	assert.Equal(t, legacyId, loaded.Id)

	// An already encrypted row without a hash only gets the hash backfilled.
	encrypted, err := common.EncryptStoredSecret("encrypted-only-key")
	require.NoError(t, err)
	require.NoError(t, db.Exec("INSERT INTO tokens (user_id, name, "+commonKeyCol+") VALUES (?, ?, ?)",
		1, "hashless", encrypted).Error)
	var hashlessId int
	require.NoError(t, db.Table("tokens").Select("id").Where("name = ?", "hashless").Scan(&hashlessId).Error)

	require.NoError(t, EncryptLegacyTokenKeys())
	backfilled := storedTokenRowOf(t, db, hashlessId)
	assert.Equal(t, encrypted, backfilled.Key, "already encrypted key must be preserved")
	require.NotNil(t, backfilled.KeyHash)
	assert.Equal(t, common.GenerateHMAC("encrypted-only-key"), *backfilled.KeyHash)
}

func TestTokenKeyUndecryptableRowFailsRead(t *testing.T) {
	withTokenCryptoSecret(t)

	db := prepareTokenKeyDB(t, sqlite.Open("file:token_key_broken?mode=memory&cache=shared"), common.DatabaseTypeSQLite)
	require.NoError(t, db.Exec("INSERT INTO tokens (user_id, name, "+commonKeyCol+") VALUES (?, ?, ?)",
		1, "broken", "enc:v1:not-a-valid-payload").Error)

	var id int
	require.NoError(t, db.Table("tokens").Select("id").Where("name = ?", "broken").Scan(&id).Error)

	_, err := GetTokenById(id)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to decrypt key of token")
}

func TestTokenKeyStoredEncryptedDatabaseMatrix(t *testing.T) {
	cases := []struct {
		name      string
		env       string
		dbType    common.DatabaseType
		dialector func(dsn string) gorm.Dialector
	}{
		{name: "mysql", env: "TEST_MYSQL_DSN", dbType: common.DatabaseTypeMySQL, dialector: func(dsn string) gorm.Dialector { return mysql.Open(dsn) }},
		{name: "postgres", env: "TEST_POSTGRES_DSN", dbType: common.DatabaseTypePostgreSQL, dialector: func(dsn string) gorm.Dialector { return postgres.Open(dsn) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dsn := os.Getenv(tc.env)
			if dsn == "" {
				t.Skip(tc.env + " is not configured")
			}
			withTokenCryptoSecret(t)
			db := prepareTokenKeyDB(t, tc.dialector(dsn), tc.dbType)

			token := Token{UserId: 1, Name: "matrix", Key: "sk-matrix-token-key"}
			require.NoError(t, db.Create(&token).Error)
			row := storedTokenRowOf(t, db, token.Id)
			require.True(t, common.IsEncryptedStoredSecret(row.Key))

			loaded, err := GetTokenByKey("sk-matrix-token-key", true)
			require.NoError(t, err)
			assert.Equal(t, "sk-matrix-token-key", loaded.Key)

			require.NoError(t, db.Exec("INSERT INTO tokens (user_id, name, "+commonKeyCol+") VALUES (?, ?, ?)",
				1, "legacy-matrix", "sk-legacy-matrix-token").Error)
			require.NoError(t, EncryptLegacyTokenKeys())
			require.NoError(t, EncryptLegacyTokenKeys())

			legacy, err := GetTokenByKey("sk-legacy-matrix-token", true)
			require.NoError(t, err)
			assert.Equal(t, "legacy-matrix", legacy.Name)
		})
	}
}
