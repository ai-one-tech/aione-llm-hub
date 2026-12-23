package repository

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/reqctx"
)

// recDB 记录 Exec 调用，用于无库校验 recordAudit。
type recDB struct{ args [][]any }

func (d *recDB) Exec(_ context.Context, _ string, a ...interface{}) (pgconn.CommandTag, error) {
	d.args = append(d.args, a)
	return pgconn.CommandTag{}, nil
}
func (d *recDB) Query(context.Context, string, ...interface{}) (pgx.Rows, error) { return nil, nil }
func (d *recDB) QueryRow(context.Context, string, ...interface{}) pgx.Row        { return nil }

func TestRecordAudit_RequiresActionAndSummary(t *testing.T) {
	db := &recDB{}
	if err := recordAudit(context.Background(), sqlc.New(db), audit.Entry{Action: "x"}); err == nil {
		t.Fatal("缺少 summary 应返回错误")
	}
	if len(db.args) != 0 {
		t.Fatal("校验失败时不应写库")
	}
}

func TestRecordAudit_MutedSkipsWrite(t *testing.T) {
	db := &recDB{}
	ctx := reqctx.WithAuditMuted(context.Background())
	if err := recordAudit(ctx, sqlc.New(db), audit.Entry{Action: "scene.create", Summary: "x"}); err != nil {
		t.Fatal(err)
	}
	if len(db.args) != 0 {
		t.Fatal("静默时不应写库")
	}
}

func TestRecordAudit_FillsOperatorAndSystemDefault(t *testing.T) {
	db := &recDB{}
	q := sqlc.New(db)
	if err := recordAudit(context.Background(), q, audit.Entry{Action: "a.b", Summary: "x"}); err != nil {
		t.Fatal(err)
	}
	if db.args[0][0] != "system" {
		t.Fatalf("无操作人应记为 system, got %v", db.args[0][0])
	}
	ctx := reqctx.WithSource(reqctx.WithOperator(context.Background(), "alice"), "mcp")
	if err := recordAudit(ctx, q, audit.Entry{Action: "a.b", Summary: "x"}); err != nil {
		t.Fatal(err)
	}
	if db.args[1][0] != "alice" || db.args[1][3] != "mcp" {
		t.Fatalf("operator/source 错误: %v", db.args[1])
	}
}
