package model

import "gorm.io/gorm"

// orgVersionBits is how many bits each organization unit version occupies in
// the packed token policy version. Twenty bits leave room for over one million
// bumps per unit while keeping the two unit versions in one int64 column.
const orgVersionBits = 20

const orgVersionMask = (1 << orgVersionBits) - 1

// ComposeOrgVersion packs the policy versions of the units a key depends on
// into a single comparable value. A mismatch against the packed live version
// is the only invalidation signal the policy gate needs.
func ComposeOrgVersion(departmentVersion, teamVersion int64) int64 {
	return (departmentVersion&orgVersionMask)<<orgVersionBits |
		(teamVersion & orgVersionMask)
}

// BumpOrgPolicyVersion increments the policy version of the given units inside
// an existing transaction. Zero identifiers are skipped.
func BumpOrgPolicyVersion(tx *gorm.DB, departmentID, teamID int) error {
	for _, unit := range []struct {
		table string
		id    int
	}{
		{"departments", departmentID},
		{"teams", teamID},
	} {
		if unit.id <= 0 {
			continue
		}
		if err := tx.Table(unit.table).Where("id = ?", unit.id).
			UpdateColumn("policy_version", gorm.Expr("policy_version + 1")).Error; err != nil {
			return err
		}
	}
	return nil
}

// BumpDepartmentPolicyVersion increments the version of a department together
// with its teams, so stopping a department invalidates every key issued against
// any unit below it.
func BumpDepartmentPolicyVersion(tx *gorm.DB, departmentID int) error {
	if departmentID <= 0 {
		return nil
	}
	if err := tx.Model(&Department{}).Where("id = ?", departmentID).
		UpdateColumn("policy_version", gorm.Expr("policy_version + 1")).Error; err != nil {
		return err
	}
	return tx.Model(&Team{}).Where("department_id = ?", departmentID).
		UpdateColumn("policy_version", gorm.Expr("policy_version + 1")).Error
}
