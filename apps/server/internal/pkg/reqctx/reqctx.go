// Package reqctx 在 context 中传递操作人与当前工作空间。
package reqctx

import "context"

type key int

const (
	operatorKey key = iota
	workspaceKey
	operatorIDKey
	sourceKey
	clientIPKey
	auditMutedKey
)

func WithOperator(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, operatorKey, name)
}

// Operator 返回登录账号名，未设置时为空。
func Operator(ctx context.Context) string {
	s, _ := ctx.Value(operatorKey).(string)
	return s
}

func WithWorkspace(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, workspaceKey, id)
}

// WorkspaceID 返回当前工作空间，ok=false 表示未设置。
func WorkspaceID(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(workspaceKey).(int64)
	return id, ok
}

// WithOperatorID 记录操作人的管理员 ID，供审计区分“本人操作”与“代他人操作”。
func WithOperatorID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, operatorIDKey, id)
}

// OperatorID 返回操作人 ID，未设置时为 0。
func OperatorID(ctx context.Context) int64 {
	id, _ := ctx.Value(operatorIDKey).(int64)
	return id
}

// WithSource 记录请求来源（http / mcp / sql_console / system）。
func WithSource(ctx context.Context, src string) context.Context {
	return context.WithValue(ctx, sourceKey, src)
}

// Source 返回请求来源，未设置时为 "system"。
func Source(ctx context.Context) string {
	if s, _ := ctx.Value(sourceKey).(string); s != "" {
		return s
	}
	return "system"
}

// WithClientIP 记录客户端 IP。
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey, ip)
}

// ClientIP 返回客户端 IP，未设置时为空。
func ClientIP(ctx context.Context) string {
	s, _ := ctx.Value(clientIPKey).(string)
	return s
}

// WithAuditMuted 让后续仓储层的逐条审计静默。仅供批量导入等场景使用：
// 调用方必须自行写入一条汇总审计，否则这些写入将无迹可查。
func WithAuditMuted(ctx context.Context) context.Context {
	return context.WithValue(ctx, auditMutedKey, true)
}

// AuditMuted 是否处于逐条审计静默状态。
func AuditMuted(ctx context.Context) bool {
	b, _ := ctx.Value(auditMutedKey).(bool)
	return b
}
