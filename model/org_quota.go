package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

var (
	ErrQuotaAmountInvalid           = errors.New("quota amount must be a positive integer")
	ErrDepartmentBudgetLower        = errors.New("department budget cannot be lower than the quota already allocated to teams")
	ErrDepartmentQuotaExhaust       = errors.New("department quota is not enough")
	ErrTeamQuotaExhaust             = errors.New("team quota is not enough")
	ErrQuotaUserNotTeamMember       = errors.New("user is not a member of this team")
	ErrQuotaUserNotDepartmentMember = errors.New("user does not belong to this department or is still in a team")
	ErrQuotaWalletLimitReached      = errors.New("wallet quota limit reached")
	ErrTeamQuotaGrantedLower        = errors.New("revoke amount exceeds the quota left in this team")
	ErrMemberQuotaInsufficient      = errors.New("member quota is not enough to revoke")
	ErrAllocationModeInvalid        = errors.New("allocation mode must be fixed or inherit")
	ErrQuotaSelectionEmpty          = errors.New("at least one member must be selected")
)

func validQuotaAmount(amount int64) bool {
	if amount <= 0 || amount > common.MaxWalletQuota {
		return false
	}
	// The wallet stores quota as int; refuse amounts that would not round-trip.
	return int64(int(amount)) == amount
}

// SetDepartmentBudget sets the total quota budget a superuser grants to a
// department. It may not fall below the quota already handed to its teams.
func SetDepartmentBudget(departmentID int, budget int64, operatorID int, remark string) error {
	_, err := setDepartmentBudget(departmentID, budget, false, operatorID, remark)
	return err
}

// SetDepartmentBudgetAll zeroes the department's remaining quota by setting the
// budget to exactly what has been allocated and consumed. The amount is read
// under the row lock, so a stale client view cannot overshoot.
func SetDepartmentBudgetAll(departmentID int, operatorID int, remark string) (int64, error) {
	return setDepartmentBudget(departmentID, 0, true, operatorID, remark)
}

func setDepartmentBudget(departmentID int, budget int64, all bool, operatorID int, remark string) (int64, error) {
	if !all && (budget < 0 || budget > common.MaxWalletQuota) {
		return 0, ErrQuotaAmountInvalid
	}
	var applied int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
		}
		if all {
			budget = department.QuotaAllocated + department.QuotaUsed
			if budget > common.MaxWalletQuota {
				return ErrQuotaAmountInvalid
			}
		}
		if budget < department.QuotaAllocated {
			return ErrDepartmentBudgetLower
		}
		applied = budget
		delta := budget - department.QuotaBudget
		if delta == 0 {
			return nil
		}
		if err := tx.Model(&Department{}).Where("id = ?", departmentID).
			UpdateColumn("quota_budget", budget).Error; err != nil {
			return err
		}
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelPlatform,
			DepartmentId: departmentID,
			Amount:       delta,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	})
	if err != nil {
		return 0, err
	}
	return applied, nil
}

// AllocateTeamQuota moves quota from a department budget to one of its teams.
func AllocateTeamQuota(departmentID, teamID int, amount int64, operatorID int, remark string) error {
	_, err := allocateTeamQuota(departmentID, teamID, amount, false, operatorID, remark)
	return err
}

// AllocateTeamQuotaAll moves the department's exact remaining quota to a team.
func AllocateTeamQuotaAll(departmentID, teamID int, operatorID int, remark string) (int64, error) {
	return allocateTeamQuota(departmentID, teamID, 0, true, operatorID, remark)
}

func allocateTeamQuota(departmentID, teamID int, amount int64, all bool, operatorID int, remark string) (int64, error) {
	if !all && !validQuotaAmount(amount) {
		return 0, ErrQuotaAmountInvalid
	}
	var applied int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
		}
		if all {
			// Match what the console shows as the department's remaining quota:
			// budget minus what teams already hold and what inheriting members
			// consumed.
			amount = department.QuotaBudget - department.QuotaAllocated - department.QuotaUsed
			if amount <= 0 {
				return nil
			}
		}
		if department.QuotaBudget-department.QuotaAllocated < amount {
			return ErrDepartmentQuotaExhaust
		}
		var team Team
		if err := lockForUpdate(tx).First(&team, teamID).Error; err != nil {
			return err
		}
		if team.DepartmentId != departmentID {
			return errors.New("team does not belong to the department")
		}
		result := tx.Model(&Department{}).
			Where("id = ? AND quota_budget - quota_allocated >= ?", departmentID, amount).
			UpdateColumn("quota_allocated", gorm.Expr("quota_allocated + ?", amount))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrDepartmentQuotaExhaust
		}
		if err := tx.Model(&Team{}).Where("id = ?", teamID).
			UpdateColumn("quota_allocated", gorm.Expr("quota_allocated + ?", amount)).Error; err != nil {
			return err
		}
		applied = amount
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelDepartment,
			DepartmentId: departmentID,
			TeamId:       teamID,
			Amount:       amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	})
	if err != nil {
		return 0, err
	}
	return applied, nil
}

// GrantMemberQuota moves quota from a team allocation to one of its members.
// The wallet update is guarded so it can never exceed the wallet quota limit.
func GrantMemberQuota(teamID, userID int, amount int64, operatorID int, remark string) error {
	_, err := grantMemberQuota(teamID, userID, amount, false, operatorID, remark)
	return err
}

// GrantMemberQuotaAll grants the team's exact remaining quota to one member.
func GrantMemberQuotaAll(teamID, userID int, operatorID int, remark string) (int64, error) {
	return grantMemberQuota(teamID, userID, 0, true, operatorID, remark)
}

func grantMemberQuota(teamID, userID int, amount int64, all bool, operatorID int, remark string) (int64, error) {
	if !all && !validQuotaAmount(amount) {
		return 0, ErrQuotaAmountInvalid
	}
	var applied int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		var team Team
		if err := lockForUpdate(tx).First(&team, teamID).Error; err != nil {
			return err
		}
		if all {
			amount = team.QuotaAllocated - team.QuotaGranted - team.QuotaUsed
			if amount <= 0 {
				return nil
			}
		}
		if team.QuotaAllocated-team.QuotaGranted < amount {
			return ErrTeamQuotaExhaust
		}
		var user User
		if err := tx.Select("id", "team_id").First(&user, userID).Error; err != nil {
			return err
		}
		if user.TeamId == 0 || user.TeamId != teamID {
			return ErrQuotaUserNotTeamMember
		}
		result := tx.Model(&User{}).
			Where("id = ? AND quota <= ?", userID, common.MaxWalletQuota-int(amount)).
			Update("quota", gorm.Expr("quota + ?", amount))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrQuotaWalletLimitReached
		}
		if err := tx.Model(&Team{}).Where("id = ?", teamID).
			UpdateColumn("quota_granted", gorm.Expr("quota_granted + ?", amount)).Error; err != nil {
			return err
		}
		applied = amount
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelTeam,
			DepartmentId: team.DepartmentId,
			TeamId:       teamID,
			UserId:       userID,
			Amount:       amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	})
	if err != nil {
		return 0, err
	}
	if applied > 0 {
		if err := cacheIncrUserQuota(userID, applied); err != nil {
			common.SysLog(common.LogText("failed to increase user quota: %s", err.Error()))
		}
	}
	return applied, nil
}

// RevokeTeamQuota returns quota from a team to its department. Only the part
// that has not been granted to members can be revoked.
func RevokeTeamQuota(departmentID, teamID int, amount int64, operatorID int, remark string) error {
	_, err := revokeTeamQuota(departmentID, teamID, amount, false, operatorID, remark)
	return err
}

// RevokeTeamQuotaAll returns the team's exact remaining quota to the department.
func RevokeTeamQuotaAll(departmentID, teamID int, operatorID int, remark string) (int64, error) {
	return revokeTeamQuota(departmentID, teamID, 0, true, operatorID, remark)
}

func revokeTeamQuota(departmentID, teamID int, amount int64, all bool, operatorID int, remark string) (int64, error) {
	if !all && !validQuotaAmount(amount) {
		return 0, ErrQuotaAmountInvalid
	}
	var applied int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
		}
		var team Team
		if err := lockForUpdate(tx).First(&team, teamID).Error; err != nil {
			return err
		}
		if team.DepartmentId != departmentID {
			return errors.New("team does not belong to the department")
		}
		if all {
			// The console shows remaining as allocated - granted - used, so revoke
			// exactly that and never claw back quota an inheriting member spent.
			amount = team.QuotaAllocated - team.QuotaGranted - team.QuotaUsed
			if amount <= 0 {
				return nil
			}
		}
		result := tx.Model(&Team{}).
			Where("id = ? AND quota_allocated - quota_granted >= ?", teamID, amount).
			UpdateColumn("quota_allocated", gorm.Expr("quota_allocated - ?", amount))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrTeamQuotaGrantedLower
		}
		result = tx.Model(&Department{}).
			Where("id = ? AND quota_allocated >= ?", departmentID, amount).
			UpdateColumn("quota_allocated", gorm.Expr("quota_allocated - ?", amount))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrDepartmentQuotaExhaust
		}
		applied = amount
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelDepartment,
			DepartmentId: departmentID,
			TeamId:       teamID,
			Amount:       -amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	})
	if err != nil {
		return 0, err
	}
	return applied, nil
}

// RevokeMemberQuota moves quota from a member wallet back to the team
// allocation. Members may have consumed part of the granted quota, so the
// wallet balance is checked before deducting.
func RevokeMemberQuota(teamID, userID int, amount int64, operatorID int, remark string) error {
	_, err := revokeMemberQuota(teamID, userID, amount, false, operatorID, remark)
	return err
}

// RevokeMemberQuotaAll returns the member's exact wallet balance to the team.
func RevokeMemberQuotaAll(teamID, userID int, operatorID int, remark string) (int64, error) {
	return revokeMemberQuota(teamID, userID, 0, true, operatorID, remark)
}

func revokeMemberQuota(teamID, userID int, amount int64, all bool, operatorID int, remark string) (int64, error) {
	if !all && !validQuotaAmount(amount) {
		return 0, ErrQuotaAmountInvalid
	}
	var applied int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		var team Team
		if err := lockForUpdate(tx).First(&team, teamID).Error; err != nil {
			return err
		}
		var user User
		if err := tx.Select("id", "team_id", "quota").First(&user, userID).Error; err != nil {
			return err
		}
		if user.TeamId == 0 || user.TeamId != teamID {
			return ErrQuotaUserNotTeamMember
		}
		if all {
			amount = int64(user.Quota)
			if amount <= 0 {
				return nil
			}
		}
		result := tx.Model(&User{}).
			Where("id = ? AND quota >= ?", userID, amount).
			Update("quota", gorm.Expr("quota - ?", amount))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrMemberQuotaInsufficient
		}
		result = tx.Model(&Team{}).
			Where("id = ? AND quota_granted >= ?", teamID, amount).
			UpdateColumn("quota_granted", gorm.Expr("quota_granted - ?", amount))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrMemberQuotaInsufficient
		}
		applied = amount
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelTeam,
			DepartmentId: team.DepartmentId,
			TeamId:       teamID,
			UserId:       userID,
			Amount:       -amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	})
	if err != nil {
		return 0, err
	}
	if applied > 0 {
		if err := cacheIncrUserQuota(userID, -applied); err != nil {
			common.SysLog(common.LogText("failed to decrease user quota: %s", err.Error()))
		}
	}
	return applied, nil
}

// quotaUserSelection keeps the first occurrence of each positive user ID so a
// duplicated selection cannot move the same quota twice.
func quotaUserSelection(userIDs []int) []int {
	seen := make(map[int]struct{}, len(userIDs))
	selected := make([]int, 0, len(userIDs))
	for _, userID := range userIDs {
		if userID <= 0 {
			continue
		}
		if _, ok := seen[userID]; ok {
			continue
		}
		seen[userID] = struct{}{}
		selected = append(selected, userID)
	}
	return selected
}

// GrantMemberQuotaBatch grants the same amount to every selected member in one
// transaction. Either the whole selection succeeds or nothing changes, so a bulk
// action can never leave the team pool partially committed.
func GrantMemberQuotaBatch(teamID int, userIDs []int, amount int64, operatorID int, remark string) (int64, error) {
	if !validQuotaAmount(amount) {
		return 0, ErrQuotaAmountInvalid
	}
	selected := quotaUserSelection(userIDs)
	if len(selected) == 0 {
		return 0, ErrQuotaSelectionEmpty
	}
	total := amount * int64(len(selected))
	if total/amount != int64(len(selected)) {
		return 0, ErrQuotaAmountInvalid
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		var team Team
		if err := lockForUpdate(tx).First(&team, teamID).Error; err != nil {
			return err
		}
		if team.QuotaAllocated-team.QuotaGranted < total {
			return ErrTeamQuotaExhaust
		}
		for _, userID := range selected {
			var user User
			if err := tx.Select("id", "team_id").First(&user, userID).Error; err != nil {
				return err
			}
			if user.TeamId == 0 || user.TeamId != teamID {
				return ErrQuotaUserNotTeamMember
			}
			result := tx.Model(&User{}).
				Where("id = ? AND quota <= ?", userID, common.MaxWalletQuota-int(amount)).
				Update("quota", gorm.Expr("quota + ?", amount))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrQuotaWalletLimitReached
			}
			if err := tx.Model(&Team{}).Where("id = ?", teamID).
				UpdateColumn("quota_granted", gorm.Expr("quota_granted + ?", amount)).Error; err != nil {
				return err
			}
			if err := tx.Create(&QuotaAllocation{
				Level:        QuotaAllocationLevelTeam,
				DepartmentId: team.DepartmentId,
				TeamId:       teamID,
				UserId:       userID,
				Amount:       amount,
				OperatorId:   operatorID,
				Remark:       remark,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, userID := range selected {
		if err := cacheIncrUserQuota(userID, amount); err != nil {
			common.SysLog(common.LogText("failed to increase user quota: %s", err.Error()))
		}
	}
	return total, nil
}

// RevokeMemberQuotaBatch moves the same amount back from every selected member
// in one transaction, and fails as a whole when any wallet cannot cover it.
func RevokeMemberQuotaBatch(teamID int, userIDs []int, amount int64, operatorID int, remark string) (int64, error) {
	if !validQuotaAmount(amount) {
		return 0, ErrQuotaAmountInvalid
	}
	selected := quotaUserSelection(userIDs)
	if len(selected) == 0 {
		return 0, ErrQuotaSelectionEmpty
	}
	total := amount * int64(len(selected))
	if total/amount != int64(len(selected)) {
		return 0, ErrQuotaAmountInvalid
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		var team Team
		if err := lockForUpdate(tx).First(&team, teamID).Error; err != nil {
			return err
		}
		if team.QuotaGranted < total {
			return ErrMemberQuotaInsufficient
		}
		for _, userID := range selected {
			var user User
			if err := tx.Select("id", "team_id").First(&user, userID).Error; err != nil {
				return err
			}
			if user.TeamId == 0 || user.TeamId != teamID {
				return ErrQuotaUserNotTeamMember
			}
			result := tx.Model(&User{}).
				Where("id = ? AND quota >= ?", userID, amount).
				Update("quota", gorm.Expr("quota - ?", amount))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrMemberQuotaInsufficient
			}
			result = tx.Model(&Team{}).
				Where("id = ? AND quota_granted >= ?", teamID, amount).
				UpdateColumn("quota_granted", gorm.Expr("quota_granted - ?", amount))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrMemberQuotaInsufficient
			}
			if err := tx.Create(&QuotaAllocation{
				Level:        QuotaAllocationLevelTeam,
				DepartmentId: team.DepartmentId,
				TeamId:       teamID,
				UserId:       userID,
				Amount:       -amount,
				OperatorId:   operatorID,
				Remark:       remark,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, userID := range selected {
		if err := cacheIncrUserQuota(userID, -amount); err != nil {
			common.SysLog(common.LogText("failed to decrease user quota: %s", err.Error()))
		}
	}
	return total, nil
}

// ValidateAllocationMode rejects unknown values instead of silently falling
// back, because a typo must not change the funding source of a whole team.
func ValidateAllocationMode(mode string) error {
	if mode != AllocationModeFixed && mode != AllocationModeInherit {
		return ErrAllocationModeInvalid
	}
	return nil
}

// SetTeamAllocationMode switches a team between holding its own allocation and
// inheriting the department pool. When it starts inheriting, the part that was
// not granted to members returns to the department; granted amounts and the
// consumed amount stay in the team (already spent quota keeps occupying the
// pool). Switching back to fixed only flips the mode: the department must
// allocate quota again.
func SetTeamAllocationMode(teamID int, mode string, operatorID int) error {
	if err := ValidateAllocationMode(mode); err != nil {
		return err
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var team Team
		if err := lockForUpdate(tx).First(&team, teamID).Error; err != nil {
			return err
		}
		if NormalizeAllocationMode(team.AllocationMode) == mode {
			return nil
		}
		updates := map[string]any{"allocation_mode": mode}
		if mode == AllocationModeInherit {
			release := team.QuotaAllocated - team.QuotaGranted
			if release < 0 {
				return ErrTeamQuotaGrantedLower
			}
			if release > 0 {
				result := tx.Model(&Department{}).
					Where("id = ? AND quota_allocated >= ?", team.DepartmentId, release).
					UpdateColumn("quota_allocated", gorm.Expr("quota_allocated - ?", release))
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != 1 {
					return ErrDepartmentQuotaExhaust
				}
				if err := tx.Create(&QuotaAllocation{
					Level:        QuotaAllocationLevelDepartment,
					DepartmentId: team.DepartmentId,
					TeamId:       teamID,
					Amount:       -release,
					OperatorId:   operatorID,
				}).Error; err != nil {
					return err
				}
			}
			// The team stops being a pool: what it already consumed becomes
			// department-level consumption, so the released amount never makes
			// spent quota available again.
			if team.QuotaUsed > 0 {
				if err := tx.Model(&Department{}).Where("id = ?", team.DepartmentId).
					UpdateColumn("quota_used", gorm.Expr("quota_used + ?", team.QuotaUsed)).Error; err != nil {
					return err
				}
				updates["quota_used"] = 0
			}
			// Only the granted part remains occupied by the team.
			updates["quota_allocated"] = team.QuotaGranted
		}
		return tx.Model(&Team{}).Where("id = ?", teamID).Updates(updates).Error
	})
}

// SetMemberAllocationMode switches one member between a wallet funded by the
// team grant and the shared pool above it. Unused granted quota returns to the
// team when it starts inheriting; the consumed part keeps occupying the team
// pool. Inheriting members get unlimited keys by default, because their
// spending is capped by the pool rather than the key, while a key quota the
// user sets later still applies.
func SetMemberAllocationMode(teamID, userID int, mode string, operatorID int) error {
	if err := ValidateAllocationMode(mode); err != nil {
		return err
	}
	var released int64
	if err := DB.Transaction(func(tx *gorm.DB) error {
		var team Team
		if err := lockForUpdate(tx).First(&team, teamID).Error; err != nil {
			return err
		}
		var user User
		if err := tx.Select("id", "team_id", "quota", "allocation_mode").First(&user, userID).Error; err != nil {
			return err
		}
		if user.TeamId == 0 || user.TeamId != teamID {
			return ErrQuotaUserNotTeamMember
		}
		if NormalizeAllocationMode(user.AllocationMode) == mode {
			return nil
		}
		if mode == AllocationModeInherit && user.Quota > 0 {
			released = int64(user.Quota)
			result := tx.Model(&User{}).
				Where("id = ? AND quota >= ?", userID, released).
				UpdateColumn("quota", 0)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrMemberQuotaInsufficient
			}
			result = tx.Model(&Team{}).
				Where("id = ? AND quota_granted >= ?", teamID, released).
				UpdateColumn("quota_granted", gorm.Expr("quota_granted - ?", released))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrMemberQuotaInsufficient
			}
			if err := tx.Create(&QuotaAllocation{
				Level:        QuotaAllocationLevelTeam,
				DepartmentId: team.DepartmentId,
				TeamId:       teamID,
				UserId:       userID,
				Amount:       -released,
				OperatorId:   operatorID,
			}).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&User{}).Where("id = ?", userID).
			UpdateColumn("allocation_mode", mode).Error; err != nil {
			return err
		}
		if mode != AllocationModeInherit {
			return nil
		}
		return tx.Model(&Token{}).Where("user_id = ?", userID).Updates(map[string]any{
			"unlimited_quota": true,
			"remain_quota":    0,
		}).Error
	}); err != nil {
		return err
	}
	if released > 0 {
		if err := cacheIncrUserQuota(userID, -released); err != nil {
			common.SysLog(common.LogText("failed to decrease user quota: %s", err.Error()))
		}
	}
	if mode == AllocationModeInherit {
		if err := InvalidateUserTokensCache(userID); err != nil {
			common.SysLog(common.LogText("failed to invalidate token cache: %s", err.Error()))
		}
	}
	return nil
}

// departmentMemberGranted returns the quota one member currently holds from
// direct department grants, net of revokes and inheriting switches recorded in
// the ledger. It keeps a revoke from taking quota that belongs to a team
// allocation.
func departmentMemberGranted(tx *gorm.DB, departmentID, userID int) (int64, error) {
	var granted int64
	err := tx.Model(&QuotaAllocation{}).
		Where("level = ? AND department_id = ? AND team_id = 0 AND user_id = ?",
			QuotaAllocationLevelDepartment, departmentID, userID).
		Select("COALESCE(SUM(amount), 0)").Scan(&granted).Error
	return granted, err
}

func departmentMembersGranted(tx *gorm.DB, departmentID int, userIDs []int) (int64, error) {
	var granted int64
	err := tx.Model(&QuotaAllocation{}).
		Where("level = ? AND department_id = ? AND team_id = 0 AND user_id IN ?",
			QuotaAllocationLevelDepartment, departmentID, userIDs).
		Select("COALESCE(SUM(amount), 0)").Scan(&granted).Error
	return granted, err
}

// GrantDepartmentMemberQuota funds a member who does not belong to any team
// directly from the department pool. The amount is reserved in the department's
// allocated quota so it stops counting as available.
func GrantDepartmentMemberQuota(departmentID, userID int, amount int64, operatorID int, remark string) error {
	_, err := grantDepartmentMemberQuota(departmentID, userID, amount, false, operatorID, remark)
	return err
}

// GrantDepartmentMemberQuotaAll funds the member with the department's exact
// remaining quota.
func GrantDepartmentMemberQuotaAll(departmentID, userID int, operatorID int, remark string) (int64, error) {
	return grantDepartmentMemberQuota(departmentID, userID, 0, true, operatorID, remark)
}

func grantDepartmentMemberQuota(departmentID, userID int, amount int64, all bool, operatorID int, remark string) (int64, error) {
	if !all && !validQuotaAmount(amount) {
		return 0, ErrQuotaAmountInvalid
	}
	var applied int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
		}
		if all {
			amount = department.QuotaBudget - department.QuotaAllocated - department.QuotaUsed
			if amount <= 0 {
				return nil
			}
		}
		if department.QuotaBudget-department.QuotaAllocated-department.QuotaUsed < amount {
			return ErrDepartmentQuotaExhaust
		}
		var user User
		if err := tx.Select("id", "team_id", "department_id").First(&user, userID).Error; err != nil {
			return err
		}
		if user.TeamId != 0 || user.DepartmentId != departmentID {
			return ErrQuotaUserNotDepartmentMember
		}
		result := tx.Model(&User{}).
			Where("id = ? AND quota <= ?", userID, common.MaxWalletQuota-int(amount)).
			Update("quota", gorm.Expr("quota + ?", amount))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrQuotaWalletLimitReached
		}
		result = tx.Model(&Department{}).
			Where("id = ? AND quota_budget - quota_allocated - quota_used >= ?", departmentID, amount).
			UpdateColumn("quota_allocated", gorm.Expr("quota_allocated + ?", amount))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrDepartmentQuotaExhaust
		}
		applied = amount
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelDepartment,
			DepartmentId: departmentID,
			UserId:       userID,
			Amount:       amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	})
	if err != nil {
		return 0, err
	}
	if applied > 0 {
		if err := cacheIncrUserQuota(userID, applied); err != nil {
			common.SysLog(common.LogText("failed to increase user quota: %s", err.Error()))
		}
	}
	return applied, nil
}

// RevokeDepartmentMemberQuota returns quota from a member wallet to the
// department pool. Only quota the member actually received from the department
// can be revoked.
func RevokeDepartmentMemberQuota(departmentID, userID int, amount int64, operatorID int, remark string) error {
	_, err := revokeDepartmentMemberQuota(departmentID, userID, amount, false, operatorID, remark)
	return err
}

// RevokeDepartmentMemberQuotaAll returns the member's exact wallet balance to
// the department.
func RevokeDepartmentMemberQuotaAll(departmentID, userID int, operatorID int, remark string) (int64, error) {
	return revokeDepartmentMemberQuota(departmentID, userID, 0, true, operatorID, remark)
}

func revokeDepartmentMemberQuota(departmentID, userID int, amount int64, all bool, operatorID int, remark string) (int64, error) {
	if !all && !validQuotaAmount(amount) {
		return 0, ErrQuotaAmountInvalid
	}
	var applied int64
	err := DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
		}
		var user User
		if err := tx.Select("id", "team_id", "department_id", "quota").First(&user, userID).Error; err != nil {
			return err
		}
		if user.TeamId != 0 || user.DepartmentId != departmentID {
			return ErrQuotaUserNotDepartmentMember
		}
		if all {
			amount = int64(user.Quota)
			if amount <= 0 {
				return nil
			}
		}
		granted, err := departmentMemberGranted(tx, departmentID, userID)
		if err != nil {
			return err
		}
		if granted < amount {
			return ErrMemberQuotaInsufficient
		}
		result := tx.Model(&User{}).
			Where("id = ? AND quota >= ?", userID, amount).
			Update("quota", gorm.Expr("quota - ?", amount))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrMemberQuotaInsufficient
		}
		result = tx.Model(&Department{}).
			Where("id = ? AND quota_allocated >= ?", departmentID, amount).
			UpdateColumn("quota_allocated", gorm.Expr("quota_allocated - ?", amount))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrDepartmentQuotaExhaust
		}
		applied = amount
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelDepartment,
			DepartmentId: departmentID,
			UserId:       userID,
			Amount:       -amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	})
	if err != nil {
		return 0, err
	}
	if applied > 0 {
		if err := cacheIncrUserQuota(userID, -applied); err != nil {
			common.SysLog(common.LogText("failed to decrease user quota: %s", err.Error()))
		}
	}
	return applied, nil
}

// GrantDepartmentMemberQuotaBatch grants the same amount to every selected
// team-less member in one transaction.
func GrantDepartmentMemberQuotaBatch(departmentID int, userIDs []int, amount int64, operatorID int, remark string) (int64, error) {
	if !validQuotaAmount(amount) {
		return 0, ErrQuotaAmountInvalid
	}
	selected := quotaUserSelection(userIDs)
	if len(selected) == 0 {
		return 0, ErrQuotaSelectionEmpty
	}
	total := amount * int64(len(selected))
	if total/amount != int64(len(selected)) {
		return 0, ErrQuotaAmountInvalid
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
		}
		if department.QuotaBudget-department.QuotaAllocated-department.QuotaUsed < total {
			return ErrDepartmentQuotaExhaust
		}
		for _, userID := range selected {
			var user User
			if err := tx.Select("id", "team_id", "department_id").First(&user, userID).Error; err != nil {
				return err
			}
			if user.TeamId != 0 || user.DepartmentId != departmentID {
				return ErrQuotaUserNotDepartmentMember
			}
			result := tx.Model(&User{}).
				Where("id = ? AND quota <= ?", userID, common.MaxWalletQuota-int(amount)).
				Update("quota", gorm.Expr("quota + ?", amount))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrQuotaWalletLimitReached
			}
			if err := tx.Create(&QuotaAllocation{
				Level:        QuotaAllocationLevelDepartment,
				DepartmentId: departmentID,
				UserId:       userID,
				Amount:       amount,
				OperatorId:   operatorID,
				Remark:       remark,
			}).Error; err != nil {
				return err
			}
		}
		result := tx.Model(&Department{}).
			Where("id = ? AND quota_budget - quota_allocated - quota_used >= ?", departmentID, total).
			UpdateColumn("quota_allocated", gorm.Expr("quota_allocated + ?", total))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrDepartmentQuotaExhaust
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, userID := range selected {
		if err := cacheIncrUserQuota(userID, amount); err != nil {
			common.SysLog(common.LogText("failed to increase user quota: %s", err.Error()))
		}
	}
	return total, nil
}

// RevokeDepartmentMemberQuotaBatch moves the same amount back from every
// selected team-less member in one transaction.
func RevokeDepartmentMemberQuotaBatch(departmentID int, userIDs []int, amount int64, operatorID int, remark string) (int64, error) {
	if !validQuotaAmount(amount) {
		return 0, ErrQuotaAmountInvalid
	}
	selected := quotaUserSelection(userIDs)
	if len(selected) == 0 {
		return 0, ErrQuotaSelectionEmpty
	}
	total := amount * int64(len(selected))
	if total/amount != int64(len(selected)) {
		return 0, ErrQuotaAmountInvalid
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
		}
		granted, err := departmentMembersGranted(tx, departmentID, selected)
		if err != nil {
			return err
		}
		if granted < total {
			return ErrMemberQuotaInsufficient
		}
		for _, userID := range selected {
			var user User
			if err := tx.Select("id", "team_id", "department_id").First(&user, userID).Error; err != nil {
				return err
			}
			if user.TeamId != 0 || user.DepartmentId != departmentID {
				return ErrQuotaUserNotDepartmentMember
			}
			result := tx.Model(&User{}).
				Where("id = ? AND quota >= ?", userID, amount).
				Update("quota", gorm.Expr("quota - ?", amount))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrMemberQuotaInsufficient
			}
			if err := tx.Create(&QuotaAllocation{
				Level:        QuotaAllocationLevelDepartment,
				DepartmentId: departmentID,
				UserId:       userID,
				Amount:       -amount,
				OperatorId:   operatorID,
				Remark:       remark,
			}).Error; err != nil {
				return err
			}
		}
		result := tx.Model(&Department{}).
			Where("id = ? AND quota_allocated >= ?", departmentID, total).
			UpdateColumn("quota_allocated", gorm.Expr("quota_allocated - ?", total))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrDepartmentQuotaExhaust
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, userID := range selected {
		if err := cacheIncrUserQuota(userID, -amount); err != nil {
			common.SysLog(common.LogText("failed to decrease user quota: %s", err.Error()))
		}
	}
	return total, nil
}

// SetDepartmentMemberAllocationMode switches a team-less member between a wallet
// funded by direct department grants and the department pool. Unused granted
// quota returns to the department when the member starts inheriting.
func SetDepartmentMemberAllocationMode(departmentID, userID int, mode string, operatorID int) error {
	if err := ValidateAllocationMode(mode); err != nil {
		return err
	}
	var released int64
	if err := DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
		}
		var user User
		if err := tx.Select("id", "team_id", "department_id", "quota", "allocation_mode").First(&user, userID).Error; err != nil {
			return err
		}
		if user.TeamId != 0 || user.DepartmentId != departmentID {
			return ErrQuotaUserNotDepartmentMember
		}
		if NormalizeAllocationMode(user.AllocationMode) == mode {
			return nil
		}
		if mode == AllocationModeInherit && user.Quota > 0 {
			released = int64(user.Quota)
			granted, err := departmentMemberGranted(tx, departmentID, userID)
			if err != nil {
				return err
			}
			if granted < released {
				return ErrMemberQuotaInsufficient
			}
			result := tx.Model(&User{}).
				Where("id = ? AND quota >= ?", userID, released).
				UpdateColumn("quota", 0)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrMemberQuotaInsufficient
			}
			result = tx.Model(&Department{}).
				Where("id = ? AND quota_allocated >= ?", departmentID, released).
				UpdateColumn("quota_allocated", gorm.Expr("quota_allocated - ?", released))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrDepartmentQuotaExhaust
			}
			if err := tx.Create(&QuotaAllocation{
				Level:        QuotaAllocationLevelDepartment,
				DepartmentId: departmentID,
				UserId:       userID,
				Amount:       -released,
				OperatorId:   operatorID,
			}).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&User{}).Where("id = ?", userID).
			UpdateColumn("allocation_mode", mode).Error; err != nil {
			return err
		}
		if mode != AllocationModeInherit {
			return nil
		}
		return tx.Model(&Token{}).Where("user_id = ?", userID).Updates(map[string]any{
			"unlimited_quota": true,
			"remain_quota":    0,
		}).Error
	}); err != nil {
		return err
	}
	if released > 0 {
		if err := cacheIncrUserQuota(userID, -released); err != nil {
			common.SysLog(common.LogText("failed to decrease user quota: %s", err.Error()))
		}
	}
	if mode == AllocationModeInherit {
		if err := InvalidateUserTokensCache(userID); err != nil {
			common.SysLog(common.LogText("failed to invalidate token cache: %s", err.Error()))
		}
	}
	return nil
}
