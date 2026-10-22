package domain

import "time"

// AdminUser 管理端用户（平台级）。密码仅以 bcrypt 哈希保存，不对外返回。
type AdminUser struct {
	ID           int64
	Username     string
	DisplayName  string
	PasswordHash string
	Status       string // active / disabled
	LastLoginAt  *time.Time
	CreatedBy    string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
