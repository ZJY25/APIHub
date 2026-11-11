package model

// UserRole binds a user to an authorization role. The platform-level system
// role on users.role stays the coarse identity; business roles live here so
// they can be replaced or scoped without touching the user record.
type UserRole struct {
	Id        uint   `json:"id" gorm:"primaryKey;autoIncrement"`
	UserId    int    `json:"user_id,string" gorm:"type:bigint;not null;uniqueIndex:idx_user_role"`
	RoleKey   string `json:"role_key" gorm:"size:64;not null;uniqueIndex:idx_user_role"`
	CreatedAt int64  `json:"created_at" gorm:"autoCreateTime;column:created_at"`
}

func (UserRole) TableName() string {
	return "user_roles"
}
