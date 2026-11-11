package model

import (
	"errors"

	"gorm.io/gorm"
)

var (
	ErrProjectDisabled        = errors.New("project is closed")
	ErrProjectMemberExists    = errors.New("user is already a project member")
	ErrProjectMemberNotMember = errors.New("user is not a project member")
)

// GetProject loads one project by id.
func GetProject(id int) (*Project, error) {
	var project Project
	if err := DB.First(&project, id).Error; err != nil {
		return nil, err
	}
	return &project, nil
}

// IsProjectMember reports whether the user belongs to the project.
func IsProjectMember(projectID, userID int) (bool, error) {
	if projectID <= 0 || userID <= 0 {
		return false, nil
	}
	var count int64
	if err := DB.Model(&ProjectMember{}).
		Where("project_id = ? AND user_id = ?", projectID, userID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// AddProjectMember links a user to a project and bumps the project policy
// version, which invalidates keys issued before the membership grant.
func AddProjectMember(projectID, userID int, role string) error {
	if role == "" {
		role = "member"
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var project Project
		if err := lockForUpdate(tx).First(&project, projectID).Error; err != nil {
			return err
		}
		if project.Status != OrgStatusEnabled {
			return ErrProjectDisabled
		}
		var existing int64
		if err := tx.Model(&ProjectMember{}).
			Where("project_id = ? AND user_id = ?", projectID, userID).
			Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return ErrProjectMemberExists
		}
		if err := tx.Create(&ProjectMember{ProjectId: uint(projectID), UserId: userID, Role: role}).Error; err != nil {
			return err
		}
		return BumpOrgPolicyVersion(tx, 0, 0, projectID)
	})
}

// RemoveProjectMember unlinks a user from a project and bumps the project
// policy version so their existing keys stop working.
func RemoveProjectMember(projectID, userID int) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Where("project_id = ? AND user_id = ?", projectID, userID).
			Delete(&ProjectMember{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrProjectMemberNotMember
		}
		return BumpOrgPolicyVersion(tx, 0, 0, projectID)
	})
}
