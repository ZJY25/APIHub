package model

import (
	"gorm.io/gorm"
)

// dropLegacyProjectSchema removes the retired project organization level from
// an existing database. The project tables and the token binding no longer have
// model definitions, so leaving them behind would keep stale rows and a column
// that nothing writes. The ledger column is kept but cleared so historical
// allocation rows stay readable.
//
// It runs before AutoMigrate: once the tables are gone the current model set
// never recreates them, and the token column drop happens while the token table
// still has its previous shape. The function is idempotent so repeated startups
// are cheap no-ops.
func dropLegacyProjectSchema(db *gorm.DB) error {
	if db == nil {
		return nil
	}

	if db.Migrator().HasTable("quota_allocations") && tableHasColumn(db, "quota_allocations", "project_id") {
		if err := db.Table("quota_allocations").Where("project_id <> 0").
			UpdateColumn("project_id", 0).Error; err != nil {
			return err
		}
	}

	for _, table := range []string{"project_members", "projects"} {
		if !db.Migrator().HasTable(table) {
			continue
		}
		if err := db.Migrator().DropTable(table); err != nil {
			return err
		}
	}

	if db.Migrator().HasTable("tokens") && tableHasColumn(db, "tokens", "project_id") {
		// SQLite refuses to drop a column an index still references, and MySQL has
		// no DROP INDEX IF EXISTS form. Both statements are idempotent enough to
		// ignore when the index is already gone.
		if db.Dialector.Name() == "mysql" {
			_ = db.Exec("ALTER TABLE tokens DROP INDEX idx_tokens_project_id").Error
		} else {
			_ = db.Exec("DROP INDEX IF EXISTS idx_tokens_project_id").Error
		}
		// Dropping through the migrator requires a model definition, which no
		// longer carries the column; all three supported databases accept the
		// same DROP COLUMN statement.
		if err := db.Exec("ALTER TABLE tokens DROP COLUMN project_id").Error; err != nil {
			return err
		}
	}
	return nil
}

// tableHasColumn inspects the live table rather than the current Go model, so a
// column removed from the struct can still be detected on an upgraded database.
func tableHasColumn(db *gorm.DB, table, column string) bool {
	var count int64
	var err error
	switch db.Dialector.Name() {
	case "sqlite":
		err = db.Raw(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, column).
			Scan(&count).Error
	case "mysql":
		err = db.Raw(`SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
			table, column).Scan(&count).Error
	case "postgres":
		err = db.Raw(`SELECT COUNT(*) FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = ? AND column_name = ?`,
			table, column).Scan(&count).Error
	default:
		return false
	}
	if err != nil {
		return false
	}
	return count > 0
}
