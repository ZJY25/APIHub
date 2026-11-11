package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

var (
	ErrQuotaAmountInvalid       = errors.New("quota amount must be a positive integer")
	ErrDepartmentBudgetLower    = errors.New("department budget cannot be lower than the quota already allocated to teams")
	ErrDepartmentQuotaExhaust   = errors.New("department quota is not enough")
	ErrTeamQuotaExhaust         = errors.New("team quota is not enough")
	ErrQuotaUserNotTeamMember   = errors.New("user is not a member of this team")
	ErrQuotaWalletLimitReached  = errors.New("wallet quota limit reached")
	ErrProjectQuotaExhaust      = errors.New("project quota is not enough")
	ErrTeamQuotaGrantedLower    = errors.New("revoke amount exceeds the quota left in this team")
	ErrMemberQuotaInsufficient  = errors.New("member quota is not enough to revoke")
	ErrProjectQuotaGrantedLower = errors.New("revoke amount exceeds the quota left in this project")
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
	if budget < 0 || budget > common.MaxWalletQuota {
		return ErrQuotaAmountInvalid
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
		}
		if budget < department.QuotaAllocated {
			return ErrDepartmentBudgetLower
		}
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
}

// AllocateTeamQuota moves quota from a department budget to one of its teams.
func AllocateTeamQuota(departmentID, teamID int, amount int64, operatorID int, remark string) error {
	if !validQuotaAmount(amount) {
		return ErrQuotaAmountInvalid
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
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
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelDepartment,
			DepartmentId: departmentID,
			TeamId:       teamID,
			Amount:       amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	})
}

// AllocateProjectQuota moves quota from a department budget to one of its
// projects. The department allocation counter includes projects, so a
// department can never hand out more than its budget through teams and
// projects together.
func AllocateProjectQuota(departmentID, projectID int, amount int64, operatorID int, remark string) error {
	if !validQuotaAmount(amount) {
		return ErrQuotaAmountInvalid
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
		}
		if department.QuotaBudget-department.QuotaAllocated < amount {
			return ErrDepartmentQuotaExhaust
		}
		var project Project
		if err := lockForUpdate(tx).First(&project, projectID).Error; err != nil {
			return err
		}
		if project.DepartmentId != departmentID {
			return errors.New("project does not belong to the department")
		}
		if project.Status != OrgStatusEnabled {
			return ErrProjectDisabled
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
		if err := tx.Model(&Project{}).Where("id = ?", projectID).
			UpdateColumn("quota_budget", gorm.Expr("quota_budget + ?", amount)).Error; err != nil {
			return err
		}
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelProject,
			DepartmentId: departmentID,
			ProjectId:    projectID,
			Amount:       amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	})
}

// GrantMemberQuota moves quota from a team allocation to one of its members.
// The wallet update is guarded so it can never exceed the wallet quota limit.
func GrantMemberQuota(teamID, userID int, amount int64, operatorID int, remark string) error {
	if !validQuotaAmount(amount) {
		return ErrQuotaAmountInvalid
	}
	if err := DB.Transaction(func(tx *gorm.DB) error {
		var team Team
		if err := lockForUpdate(tx).First(&team, teamID).Error; err != nil {
			return err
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
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelTeam,
			DepartmentId: team.DepartmentId,
			TeamId:       teamID,
			UserId:       userID,
			Amount:       amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	}); err != nil {
		return err
	}
	if err := cacheIncrUserQuota(userID, amount); err != nil {
		common.SysLog(common.LogText("failed to increase user quota: %s", err.Error()))
	}
	return nil
}

// RevokeTeamQuota returns quota from a team to its department. Only the part
// that has not been granted to members can be revoked.
func RevokeTeamQuota(departmentID, teamID int, amount int64, operatorID int, remark string) error {
	if !validQuotaAmount(amount) {
		return ErrQuotaAmountInvalid
	}
	return DB.Transaction(func(tx *gorm.DB) error {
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
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelDepartment,
			DepartmentId: departmentID,
			TeamId:       teamID,
			Amount:       -amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	})
}

// RevokeMemberQuota moves quota from a member wallet back to the team
// allocation. Members may have consumed part of the granted quota, so the
// wallet balance is checked before deducting.
func RevokeMemberQuota(teamID, userID int, amount int64, operatorID int, remark string) error {
	if !validQuotaAmount(amount) {
		return ErrQuotaAmountInvalid
	}
	if err := DB.Transaction(func(tx *gorm.DB) error {
		var team Team
		if err := lockForUpdate(tx).First(&team, teamID).Error; err != nil {
			return err
		}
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
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelTeam,
			DepartmentId: team.DepartmentId,
			TeamId:       teamID,
			UserId:       userID,
			Amount:       -amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	}); err != nil {
		return err
	}
	if err := cacheIncrUserQuota(userID, -amount); err != nil {
		common.SysLog(common.LogText("failed to decrease user quota: %s", err.Error()))
	}
	return nil
}

// RevokeProjectQuota returns quota from a project to its department. Only the
// part that has not been spent by the project can be revoked.
func RevokeProjectQuota(departmentID, projectID int, amount int64, operatorID int, remark string) error {
	if !validQuotaAmount(amount) {
		return ErrQuotaAmountInvalid
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var department Department
		if err := lockForUpdate(tx).First(&department, departmentID).Error; err != nil {
			return err
		}
		var project Project
		if err := lockForUpdate(tx).First(&project, projectID).Error; err != nil {
			return err
		}
		if project.DepartmentId != departmentID {
			return errors.New("project does not belong to the department")
		}
		result := tx.Model(&Project{}).
			Where("id = ? AND quota_budget - quota_allocated >= ?", projectID, amount).
			UpdateColumn("quota_budget", gorm.Expr("quota_budget - ?", amount))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrProjectQuotaGrantedLower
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
		return tx.Create(&QuotaAllocation{
			Level:        QuotaAllocationLevelProject,
			DepartmentId: departmentID,
			ProjectId:    projectID,
			Amount:       -amount,
			OperatorId:   operatorID,
			Remark:       remark,
		}).Error
	})
}
