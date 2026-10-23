// Package reqctx 在 context 中传递操作人与当前工作空间。
package reqctx

import "context"

type key int

const (
	operatorKey key = iota
	workspaceKey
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
