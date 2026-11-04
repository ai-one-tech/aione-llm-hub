package domain

import "time"

// AdminUser 管理端用户（平台级）。密码仅以 bcrypt 哈希保存，不对外返回。
type AdminUser struct {
	ID           int64
	Username     string
	DisplayName  string
	Email        string // 自助注册用户的邮箱（小写）；管理员创建/存量用户为空
	PasswordHash string
	IsSuper      bool   // 超级管理员：无需关联工作空间，拥有全部权限
	Status       string // active / disabled
	LastLoginAt  *time.Time
	CreatedBy    string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Membership 用户与工作空间的一条关联（仅含展示所需字段）。
type Membership struct {
	Workspace Workspace
	User      AdminUser
}
