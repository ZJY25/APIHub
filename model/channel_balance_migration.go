package model

import (
	"math"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// channelBalanceCnyMigrationDoneKey marks the one-time conversion of stored
// channel balances from USD to CNY.
const channelBalanceCnyMigrationDoneKey = "ChannelBalanceCurrencyCnyMigratedV1"

// MigrateChannelBalanceToCNY converts every stored channel balance from USD to
// CNY once. Channel.Balance changed meaning, so an unconverted row would be
// read as CNY and under-report the balance by roughly the exchange rate. The
// conversion runs on the master node and is idempotent through an option
// marker; a failed run leaves the marker unset and retries on the next start.
func MigrateChannelBalanceToCNY() error {
	return migrateChannelBalanceToCNY(DB)
}

func migrateChannelBalanceToCNY(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	if !db.Migrator().HasTable(&Channel{}) {
		return nil
	}
	if optionValueEquals(db, channelBalanceCnyMigrationDoneKey, "1") {
		return nil
	}

	rate := operation_setting.USDExchangeRate
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 {
		return common.NewMessage("USD exchange rate must be greater than zero before migrating channel balances")
	}
	rateDecimal := decimal.NewFromFloat(rate)

	var channels []Channel
	if err := db.Select("id", "balance").Find(&channels).Error; err != nil {
		return err
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		for _, channel := range channels {
			if channel.Balance == 0 || math.IsNaN(channel.Balance) || math.IsInf(channel.Balance, 0) {
				continue
			}
			balanceCNY := decimal.NewFromFloat(channel.Balance).Mul(rateDecimal).Round(2).InexactFloat64()
			if err := tx.Model(&Channel{}).Where("id = ?", channel.Id).Update("balance", balanceCNY).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return setUserIDMigrationOption(db, channelBalanceCnyMigrationDoneKey, "1")
}
