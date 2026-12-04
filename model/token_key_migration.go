package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
)

// EncryptLegacyTokenKeys encrypts token keys that are still stored as plaintext
// and backfills key_hash for rows that lack it. It runs on the master node at
// startup, is idempotent, and skips rows that are already converted.
func EncryptLegacyTokenKeys() error {
	const batchSize = 200
	migrated := 0
	lastID := 0
	for {
		var rows []struct {
			Id      int
			Key     string
			KeyHash *string
		}
		if err := DB.Table("tokens").
			Select("id, "+commonKeyCol+", key_hash").
			Where("id > ? AND "+commonKeyCol+" <> ''", lastID).
			Order("id ASC").
			Limit(batchSize).
			Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			lastID = row.Id
			plain := row.Key
			encrypted := common.IsEncryptedStoredSecret(row.Key)
			if encrypted {
				decrypted, err := common.DecryptStoredSecret(row.Key)
				if err != nil {
					return fmt.Errorf("failed to decrypt key of token %d: %w", row.Id, err)
				}
				plain = decrypted
			}
			hash := common.GenerateHMAC(plain)
			if encrypted && row.KeyHash != nil && *row.KeyHash == hash {
				continue
			}
			stored := row.Key
			if !encrypted {
				var err error
				stored, err = common.EncryptStoredSecret(plain)
				if err != nil {
					return fmt.Errorf("failed to encrypt key of token %d: %w", row.Id, err)
				}
			}
			result := DB.Exec(
				"UPDATE tokens SET "+commonKeyCol+" = ?, key_hash = ? WHERE id = ? AND "+commonKeyCol+" = ?",
				stored, hash, row.Id, row.Key,
			)
			if result.Error != nil {
				return result.Error
			}
			migrated += int(result.RowsAffected)
		}
	}
	if migrated > 0 {
		common.SysLog(common.LogText("converted %d token keys at rest", migrated))
	}
	return nil
}
