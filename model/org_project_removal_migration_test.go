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

// Legacy shapes stand in for the retired project level so the migration can be
// exercised against a database created by a previous release.
type legacyProjectTable struct {
	Id           int    `gorm:"primaryKey;autoIncrement"`
	Name         string `gorm:"size:100;not null"`
	DepartmentId int    `gorm:"type:int;not null;index"`
}

func (legacyProjectTable) TableName() string { return "projects" }

type legacyProjectMemberTable struct {
	ProjectId int `gorm:"primaryKey;autoIncrement:false"`
	UserId    int `gorm:"primaryKey;autoIncrement:false"`
}

func (legacyProjectMemberTable) TableName() string { return "project_members" }

type legacyTokenProjectTable struct {
	Id        int    `gorm:"primaryKey;autoIncrement"`
	Key       string `gorm:"size:64"`
	ProjectId int    `gorm:"type:int;default:0;index"`
}

func (legacyTokenProjectTable) TableName() string { return "tokens" }

type legacyQuotaAllocationTable struct {
	Id        int    `gorm:"primaryKey;autoIncrement"`
	Level     string `gorm:"type:varchar(20);not null"`
	ProjectId int    `gorm:"type:int;default:0;index"`
	Amount    int64  `gorm:"bigint;not null"`
}

func (legacyQuotaAllocationTable) TableName() string { return "quota_allocations" }

func testDropLegacyProjectSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	// The scratch database may still hold rows from an earlier test; start from
	// a clean legacy shape so the assertions below are independent of test order.
	for _, table := range []string{"projects", "project_members", "tokens", "quota_allocations"} {
		db.Migrator().DropTable(table)
	}
	require.NoError(t, db.AutoMigrate(
		&legacyProjectTable{},
		&legacyProjectMemberTable{},
		&legacyTokenProjectTable{},
		&legacyQuotaAllocationTable{},
	))
	require.NoError(t, db.Create(&legacyProjectTable{Name: "alpha", DepartmentId: 1}).Error)
	require.NoError(t, db.Create(&legacyProjectMemberTable{ProjectId: 1, UserId: 2}).Error)
	require.NoError(t, db.Create(&legacyTokenProjectTable{Key: "sk-legacy", ProjectId: 7}).Error)
	require.NoError(t, db.Create(&legacyQuotaAllocationTable{Level: "project", ProjectId: 7, Amount: 500}).Error)

	require.NoError(t, dropLegacyProjectSchema(db))

	assert.False(t, db.Migrator().HasTable("projects"))
	assert.False(t, db.Migrator().HasTable("project_members"))
	assert.False(t, tableHasColumn(db, "tokens", "project_id"), "the token binding must be dropped")
	assert.True(t, tableHasColumn(db, "quota_allocations", "project_id"), "the ledger column is kept for history")

	var allocation legacyQuotaAllocationTable
	require.NoError(t, db.First(&allocation).Error)
	assert.Equal(t, 0, allocation.ProjectId)
	assert.EqualValues(t, 500, allocation.Amount)

	// A second startup must be a no-op rather than an error.
	require.NoError(t, dropLegacyProjectSchema(db))
}

func TestDropLegacyProjectSchemaSQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:project_removal?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	testDropLegacyProjectSchema(t, db)
}

func TestDropLegacyProjectSchemaMySQL(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	testDropLegacyProjectSchema(t, db)
}

func TestDropLegacyProjectSchemaPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	testDropLegacyProjectSchema(t, db)
}

// useMigrationDB points the startup migration at the given database and
// database type, because migrations branch on the configured engine.
func useMigrationDB(t *testing.T, db *gorm.DB, databaseType common.DatabaseType) {
	t.Helper()
	previousDB := DB
	previousType := common.MainDatabaseType()
	DB = db
	common.SetMainDatabaseType(databaseType)
	initCol()
	t.Cleanup(func() {
		DB = previousDB
		common.SetMainDatabaseType(previousType)
		initCol()
	})
}

// dropAllTables removes every table the startup migration could have created so
// the next run exercises the fresh-database path.
func dropAllTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	var query string
	switch db.Dialector.Name() {
	case "sqlite":
		query = `SELECT name AS name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`
	case "mysql":
		query = `SELECT table_name AS name FROM information_schema.tables WHERE table_schema = DATABASE()`
	case "postgres":
		query = `SELECT tablename AS name FROM pg_tables WHERE schemaname = current_schema()`
	default:
		t.Fatalf("unsupported database: %s", db.Dialector.Name())
	}
	var tables []string
	rows, err := db.Raw(query).Rows()
	require.NoError(t, err)
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		tables = append(tables, name)
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	for _, table := range tables {
		require.NoError(t, db.Migrator().DropTable(table))
	}
}

func runFreshMigration(t *testing.T, db *gorm.DB, databaseType common.DatabaseType) {
	t.Helper()
	dropAllTables(t, db)
	useMigrationDB(t, db, databaseType)

	require.NoError(t, migrateDB())
	// A restart must not recreate removed level or repeat a failing migration.
	require.NoError(t, migrateDB())

	for _, table := range []string{"departments", "teams", "quota_allocations", "tokens", "users"} {
		assert.True(t, db.Migrator().HasTable(table), "%s must exist after migration", table)
	}
	assert.True(t, tableHasColumn(db, "departments", "quota_used"))
	assert.True(t, tableHasColumn(db, "teams", "quota_used"))
	assert.True(t, tableHasColumn(db, "teams", "allocation_mode"))
	assert.True(t, tableHasColumn(db, "users", "allocation_mode"))
	assert.False(t, tableHasColumn(db, "tokens", "project_id"))
	assert.False(t, db.Migrator().HasTable("projects"))
}

func runLegacyUpgradeMigration(t *testing.T, db *gorm.DB, databaseType common.DatabaseType) {
	t.Helper()
	dropAllTables(t, db)
	useMigrationDB(t, db, databaseType)

	require.NoError(t, db.AutoMigrate(
		&legacyProjectTable{},
		&legacyProjectMemberTable{},
		&legacyTokenProjectTable{},
		&legacyQuotaAllocationTable{},
	))
	require.NoError(t, db.Create(&legacyProjectTable{Name: "alpha", DepartmentId: 1}).Error)
	require.NoError(t, db.Create(&legacyProjectMemberTable{ProjectId: 1, UserId: 2}).Error)
	require.NoError(t, db.Create(&legacyTokenProjectTable{Key: "sk-legacy", ProjectId: 7}).Error)
	require.NoError(t, db.Create(&legacyQuotaAllocationTable{Level: "project", ProjectId: 7, Amount: 500}).Error)

	require.NoError(t, migrateDB())
	require.NoError(t, migrateDB())

	assert.False(t, db.Migrator().HasTable("projects"))
	assert.False(t, db.Migrator().HasTable("project_members"))
	assert.False(t, tableHasColumn(db, "tokens", "project_id"))
	assert.True(t, tableHasColumn(db, "quota_allocations", "project_id"))
	assert.True(t, tableHasColumn(db, "teams", "allocation_mode"))
	assert.True(t, tableHasColumn(db, "users", "allocation_mode"))

	// Existing rows survive the upgrade with their data intact.
	var tokenKey string
	require.NoError(t, db.Table("tokens").Select(commonKeyCol).Where("id = ?", 1).Scan(&tokenKey).Error)
	assert.Equal(t, "sk-legacy", tokenKey)
	var allocation legacyQuotaAllocationTable
	require.NoError(t, db.First(&allocation).Error)
	assert.EqualValues(t, 500, allocation.Amount)
	assert.Equal(t, 0, allocation.ProjectId)
}

func TestFullMigrationFreshSQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:full_migration_fresh?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runFreshMigration(t, db, common.DatabaseTypeSQLite)
	runLegacyUpgradeMigration(t, db, common.DatabaseTypeSQLite)
}

func TestFullMigrationFreshMySQL(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runFreshMigration(t, db, common.DatabaseTypeMySQL)
	runLegacyUpgradeMigration(t, db, common.DatabaseTypeMySQL)
}

func TestFullMigrationFreshPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runFreshMigration(t, db, common.DatabaseTypePostgreSQL)
	runLegacyUpgradeMigration(t, db, common.DatabaseTypePostgreSQL)
}
