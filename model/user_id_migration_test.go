package model

import (
	"fmt"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestMigrateUserIDsToSnowflakeRemapsReferencesAndIsIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&User{}, &Token{}, &UserSession{}, &CasbinRule{}, &Option{}))

	inviter := User{Id: 1, Username: "legacy-inviter", AffCode: "legacy-inviter", AuthVersion: 1}
	invitee := User{Id: 2, Username: "legacy-invitee", AffCode: "legacy-invitee", AuthVersion: 1, InviterId: 1}
	require.NoError(t, db.Create(&inviter).Error)
	require.NoError(t, db.Create(&invitee).Error)
	require.NoError(t, db.Create(&Token{UserId: 1, Key: "legacy-token", Name: "legacy"}).Error)
	require.NoError(t, db.Create(&CasbinRule{
		Ptype: "p", V0: "user:1", V1: "channel", V2: "read", V3: "allow",
	}).Error)
	// Deployments without a separate log database keep logs in the main database.
	require.NoError(t, db.Exec("CREATE TABLE logs (id INTEGER PRIMARY KEY, user_id INTEGER)").Error)
	require.NoError(t, db.Exec("CREATE TABLE audit_logs (id INTEGER PRIMARY KEY, user_id INTEGER)").Error)
	require.NoError(t, db.Exec("INSERT INTO logs (id, user_id) VALUES (1, 1), (2, 2)").Error)
	require.NoError(t, db.Exec("INSERT INTO audit_logs (id, user_id) VALUES (1, 2)").Error)

	require.NoError(t, migrateUserIDsToSnowflake(db, nil))

	var migratedInviter, migratedInvitee User
	require.NoError(t, db.Unscoped().Where("username = ?", "legacy-inviter").First(&migratedInviter).Error)
	require.NoError(t, db.Unscoped().Where("username = ?", "legacy-invitee").First(&migratedInvitee).Error)
	require.NotEqual(t, 1, migratedInviter.Id)
	require.NotEqual(t, 2, migratedInvitee.Id)
	require.Greater(t, int64(migratedInviter.Id), int64(1)<<40)
	require.Equal(t, migratedInviter.Id, migratedInvitee.InviterId)

	var migratedToken Token
	require.NoError(t, db.Where("key_hash = ?", common.GenerateHMAC("legacy-token")).First(&migratedToken).Error)
	require.Equal(t, migratedInviter.Id, migratedToken.UserId)

	var subjects []string
	require.NoError(t, db.Model(&CasbinRule{}).Pluck("v0", &subjects).Error)
	require.Equal(t, []string{fmt.Sprintf("user:%d", migratedInviter.Id)}, subjects)

	var logUserIDs []int
	require.NoError(t, db.Table("logs").Order("id asc").Pluck("user_id", &logUserIDs).Error)
	require.Equal(t, []int{migratedInviter.Id, migratedInvitee.Id}, logUserIDs)
	var auditUserID int
	require.NoError(t, db.Table("audit_logs").Select("user_id").Scan(&auditUserID).Error)
	require.Equal(t, migratedInvitee.Id, auditUserID)

	// A second startup must keep the ids stable.
	require.NoError(t, migrateUserIDsToSnowflake(db, nil))
	var afterSecondRun User
	require.NoError(t, db.Unscoped().Where("username = ?", "legacy-inviter").First(&afterSecondRun).Error)
	require.Equal(t, migratedInviter.Id, afterSecondRun.Id)
}

func TestUserBeforeCreateAssignsSnowflakeID(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&User{}))

	user := User{Username: "new-user", AffCode: "new-user", AuthVersion: 1}
	require.NoError(t, db.Create(&user).Error)
	require.Greater(t, int64(user.Id), int64(1)<<40)

	var stored User
	require.NoError(t, db.First(&stored, user.Id).Error)
	require.Equal(t, user.Id, stored.Id)
}

func TestUserIDIsSerializedAsString(t *testing.T) {
	data, err := common.Marshal(User{Id: 1})
	require.NoError(t, err)
	require.Contains(t, string(data), `"id":"1"`)

	var decoded User
	require.NoError(t, common.Unmarshal([]byte(`{"id":"123456789012345678"}`), &decoded))
	require.Equal(t, 123456789012345678, decoded.Id)
}
