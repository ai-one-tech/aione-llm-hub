package admin

import (
	"context"
	"log/slog"
	"strconv"
	"unicode/utf8"

	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

// emitAudit 以独立事务写入审计事件。这类事件发生在业务数据已提交之后（或根本不写库），
// 无法与业务回滚绑定，因此写入失败只记日志，不影响业务结果。rec 为空时为空操作。
func emitAudit(ctx context.Context, rec port.AuditRecorder, e audit.Entry) {
	if rec == nil {
		return
	}
	if err := rec.Record(ctx, e); err != nil {
		slog.Error("审计写入失败", "action", e.Action, "err", err)
	}
}

// truncateText 按字符数截断（不会截出半个 UTF-8 字符），超长时追加省略号。
func truncateText(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "..."
}

// clip 按字符数硬截断，不追加省略号（用于账号名等有定长要求的字段）。
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func idStr(id int64) string { return strconv.FormatInt(id, 10) }

// capList 汇总明细只保留前 n 项，避免批量导入把审计行撑得过大。
func capList(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// wsFrom 取 context 中的当前工作空间，未设置为 0。
func wsFrom(ctx context.Context) int64 {
	id, _ := reqctx.WorkspaceID(ctx)
	return id
}
