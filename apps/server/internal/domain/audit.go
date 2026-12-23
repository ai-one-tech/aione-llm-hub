package domain

import "time"

// AuditLog 一条审计记录。
type AuditLog struct {
	ID          int64
	CreatedAt   time.Time
	Operator    string
	OperatorID  *int64
	WorkspaceID *int64
	Source      string
	IP          string
	Action      string
	TargetType  string
	TargetID    string
	TargetName  string
	Success     bool
	Summary     string
	Detail      []byte // JSON
}

// AuditFilter 审计列表过滤条件；零值表示不过滤。
type AuditFilter struct {
	Operator   string
	Action     string // 精确动作码或前缀（如 user 匹配 user.*）
	TargetType string
	Source     string
	Success    *bool
	From, To   *time.Time
	Keyword    string
}
