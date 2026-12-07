package domain

import "time"

// McpTokenPrefix MCP 管理令牌前缀。
const McpTokenPrefix = "mcp_"

// McpToken MCP 管理令牌：绑定工作空间与用户，继承该用户在该空间的权限。库内只存哈希。
type McpToken struct {
	ID          int64
	WorkspaceID int64
	UserID      int64
	Name        string
	TokenPrefix string // 展示用前缀，如 mcp_ab12cd
	Enc         string // 令牌密文（AES-GCM），为空表示创建于旧版本、无法再次查看；不得对外输出
	Status      string
	ExpireAt    *time.Time
	LastUsedAt  *time.Time
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Usable 是否启用且未过期。
func (t *McpToken) Usable(now time.Time) bool {
	if t.Status != StatusActive {
		return false
	}
	return t.ExpireAt == nil || now.Before(*t.ExpireAt)
}
