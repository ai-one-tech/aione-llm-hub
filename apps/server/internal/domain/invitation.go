package domain

import "time"

// 工作空间内的成员角色。
const (
	RoleAdmin  = "admin"  // 可管理本空间成员与邀请
	RoleMember = "member" // 仅使用业务功能
	// RoleSuper 仅用于展示：超级管理员不依赖成员关系，天然拥有全部空间的管理权。
	RoleSuper = "super"
)

// 邀请状态。过期不落库，由 Invitation.Effective 按 ExpiresAt 动态判定。
const (
	InvitePending  = "pending"
	InviteAccepted = "accepted"
	InviteRevoked  = "revoked"
	InviteExpired  = "expired"
)

// ValidRole 是否为可分配的空间角色。
func ValidRole(r string) bool { return r == RoleAdmin || r == RoleMember }

// WorkspaceMember 工作空间成员（含角色）。
type WorkspaceMember struct {
	UserID      int64
	Username    string
	DisplayName string
	Email       string
	Status      string
	Role        string
	LastLoginAt *time.Time
	JoinedAt    time.Time
}

// Invitation 工作空间邀请。token 仅在创建/重发时以明文返回一次，库内只存哈希。
type Invitation struct {
	ID            int64
	WorkspaceID   int64
	WorkspaceName string // 仅按 token 查询时填充
	Email         string
	Role          string
	Status        string
	InvitedBy     string
	ExpiresAt     time.Time
	LastSentAt    *time.Time
	LastSendError string
	CreatedAt     time.Time
}

// Effective 返回含过期判定的状态。
func (i *Invitation) Effective(now time.Time) string {
	if i.Status == InvitePending && !i.ExpiresAt.After(now) {
		return InviteExpired
	}
	return i.Status
}
