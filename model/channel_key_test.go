package model

import (
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// prepareChannelKeyDB swaps the package database for one freshly migrated
// channels table and keeps column quoting in sync with the tested dialect.
func prepareChannelKeyDB(t *testing.T, dialector gorm.Dialector, dbType common.DatabaseType) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(dialector, &gorm.Config{})
	require.NoError(t, err)
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	require.NoError(t, db.Migrator().DropTable("channels", "channel_departments", "abilities"))
	require.NoError(t, db.AutoMigrate(&Channel{}, &ChannelDepartment{}, &Ability{}))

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

func withChannelCryptoSecret(t *testing.T) {
	t.Helper()
	previous := common.CryptoSecret
	common.CryptoSecret = "channel-key-test-secret"
	t.Cleanup(func() { common.CryptoSecret = previous })
}

// storedChannelKey reads the raw column value, bypassing the decryption hook.
func storedChannelKey(t *testing.T, db *gorm.DB, id int) string {
	t.Helper()
	var stored string
	require.NoError(t, db.Table("channels").Select(commonKeyCol).Where("id = ?", id).Scan(&stored).Error)
	return stored
}

func TestChannelKeyStoredEncryptedAtRest(t *testing.T) {
	withChannelCryptoSecret(t)

	db := prepareChannelKeyDB(t, sqlite.Open("file:channel_key_at_rest?mode=memory&cache=shared"), common.DatabaseTypeSQLite)

	single := Channel{Name: "primary", Key: "sk-plain-single", Models: "gpt-4o"}
	require.NoError(t, db.Create(&single).Error)
	assert.Equal(t, "sk-plain-single", single.Key, "in-memory channel keeps the plaintext key")

	stored := storedChannelKey(t, db, single.Id)
	assert.True(t, common.IsEncryptedStoredSecret(stored))
	assert.NotContains(t, stored, "sk-plain-single")

	reloaded, err := GetChannelById(single.Id, true)
	require.NoError(t, err)
	assert.Equal(t, "sk-plain-single", reloaded.Key)

	multi := Channel{Name: "multi", Key: "sk-first\nsk-second", Models: "gpt-4o"}
	require.NoError(t, db.Create(&multi).Error)
	reloadedMulti, err := GetChannelById(multi.Id, true)
	require.NoError(t, err)
	assert.Equal(t, []string{"sk-first", "sk-second"}, reloadedMulti.GetKeys())

	vertex := Channel{Name: "vertex", Key: `["sk-json-a","sk-json-b"]`, Models: "gpt-4o"}
	require.NoError(t, db.Create(&vertex).Error)
	reloadedVertex, err := GetChannelById(vertex.Id, true)
	require.NoError(t, err)
	vertexKeys := reloadedVertex.GetKeys()
	require.Len(t, vertexKeys, 2)
	assert.Contains(t, vertexKeys[0], "sk-json-a")
	assert.Contains(t, vertexKeys[1], "sk-json-b")
}

func TestChannelKeyRotationAndUnchangedUpdate(t *testing.T) {
	withChannelCryptoSecret(t)

	db := prepareChannelKeyDB(t, sqlite.Open("file:channel_key_update?mode=memory&cache=shared"), common.DatabaseTypeSQLite)

	channel := Channel{Name: "rotate", Key: "sk-before-rotation", Models: "gpt-4o"}
	require.NoError(t, db.Create(&channel).Error)

	channel.Key = "sk-after-rotation"
	require.NoError(t, db.Model(&channel).Updates(&channel).Error)
	assert.Equal(t, "sk-after-rotation", channel.Key)

	reloaded, err := GetChannelById(channel.Id, true)
	require.NoError(t, err)
	assert.Equal(t, "sk-after-rotation", reloaded.Key)

	// An update that does not carry a key must keep the stored credential.
	require.NoError(t, db.Model(&Channel{}).Where("id = ?", channel.Id).Updates(Channel{Name: "renamed"}).Error)
	reloaded, err = GetChannelById(channel.Id, true)
	require.NoError(t, err)
	assert.Equal(t, "sk-after-rotation", reloaded.Key)
}

func TestBatchInsertChannelsEncryptsKeys(t *testing.T) {
	withChannelCryptoSecret(t)

	db := prepareChannelKeyDB(t, sqlite.Open("file:channel_key_batch?mode=memory&cache=shared"), common.DatabaseTypeSQLite)

	require.NoError(t, BatchInsertChannels([]Channel{
		{Name: "batch-one", Key: "sk-batch-one", Models: "gpt-4o"},
		{Name: "batch-two", Key: "sk-batch-two", Models: "gpt-4o"},
	}))

	var channels []Channel
	require.NoError(t, db.Order("id ASC").Find(&channels).Error)
	require.Len(t, channels, 2)
	assert.Equal(t, "sk-batch-one", channels[0].Key)
	assert.Equal(t, "sk-batch-two", channels[1].Key)
	for _, channel := range channels {
		assert.True(t, common.IsEncryptedStoredSecret(storedChannelKey(t, db, channel.Id)))
	}
}

func TestEncryptLegacyChannelKeysIsIdempotent(t *testing.T) {
	withChannelCryptoSecret(t)

	db := prepareChannelKeyDB(t, sqlite.Open("file:channel_key_migration?mode=memory&cache=shared"), common.DatabaseTypeSQLite)

	require.NoError(t, db.Exec("INSERT INTO channels (name, "+commonKeyCol+") VALUES (?, ?)", "legacy", "sk-legacy-plaintext").Error)
	var legacyId int
	require.NoError(t, db.Table("channels").Select("id").Where("name = ?", "legacy").Scan(&legacyId).Error)

	require.NoError(t, EncryptLegacyChannelKeys())
	first := storedChannelKey(t, db, legacyId)
	require.True(t, common.IsEncryptedStoredSecret(first))

	decrypted, err := common.DecryptStoredSecret(first)
	require.NoError(t, err)
	assert.Equal(t, "sk-legacy-plaintext", decrypted)

	require.NoError(t, EncryptLegacyChannelKeys())
	assert.Equal(t, first, storedChannelKey(t, db, legacyId), "second run must not re-encrypt")
}

func TestChannelKeyUndecryptableRowFailsRead(t *testing.T) {
	withChannelCryptoSecret(t)

	db := prepareChannelKeyDB(t, sqlite.Open("file:channel_key_broken?mode=memory&cache=shared"), common.DatabaseTypeSQLite)
	require.NoError(t, db.Exec("INSERT INTO channels (name, "+commonKeyCol+") VALUES (?, ?)", "broken", "enc:v1:not-a-valid-payload").Error)

	var id int
	require.NoError(t, db.Table("channels").Select("id").Where("name = ?", "broken").Scan(&id).Error)

	_, err := GetChannelById(id, true)
	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "failed to decrypt key of channel"))
}

func TestChannelKeyStoredEncryptedAtRestDatabaseMatrix(t *testing.T) {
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
			withChannelCryptoSecret(t)
			db := prepareChannelKeyDB(t, tc.dialector(dsn), tc.dbType)

			channel := Channel{Name: "matrix", Key: "sk-matrix-key", Models: "gpt-4o"}
			require.NoError(t, db.Create(&channel).Error)
			stored := storedChannelKey(t, db, channel.Id)
			require.True(t, common.IsEncryptedStoredSecret(stored))

			reloaded, err := GetChannelById(channel.Id, true)
			require.NoError(t, err)
			assert.Equal(t, "sk-matrix-key", reloaded.Key)

			require.NoError(t, db.Exec("INSERT INTO channels (name, "+commonKeyCol+") VALUES (?, ?)", "legacy-matrix", "sk-legacy-matrix").Error)
			require.NoError(t, EncryptLegacyChannelKeys())
			require.NoError(t, EncryptLegacyChannelKeys())

			var legacy Channel
			require.NoError(t, db.Where("name = ?", "legacy-matrix").First(&legacy).Error)
			assert.Equal(t, "sk-legacy-matrix", legacy.Key)
		})
	}
}
