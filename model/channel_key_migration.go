package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"
)

// EncryptLegacyChannelKeys encrypts channel credentials that are still stored as
// plaintext. It runs on the master node at startup, is idempotent, and only
// touches rows that do not already carry the encryption prefix.
func EncryptLegacyChannelKeys() error {
	const batchSize = 200
	encrypted := 0
	lastID := 0
	for {
		var rows []struct {
			Id  int
			Key string
		}
		if err := DB.Table("channels").
			Select("id, "+commonKeyCol).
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
			if common.IsEncryptedStoredSecret(row.Key) {
				continue
			}
			encryptedKey, err := common.EncryptStoredSecret(row.Key)
			if err != nil {
				return fmt.Errorf("failed to encrypt key of channel %d: %w", row.Id, err)
			}
			result := DB.Exec(
				"UPDATE channels SET "+commonKeyCol+" = ? WHERE id = ? AND "+commonKeyCol+" = ?",
				encryptedKey, row.Id, row.Key,
			)
			if result.Error != nil {
				return result.Error
			}
			encrypted += int(result.RowsAffected)
		}
	}
	if encrypted > 0 {
		common.SysLog(common.LogText("encrypted %d channel credentials at rest", encrypted))
	}
	return nil
}
