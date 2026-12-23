package repository

import (
	"context"
	"os"
	"strings"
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

func TestRecordAudit_StripsNULSoRowStaysWritable(t *testing.T) {
	db := &recDB{}
	ctx := reqctx.WithOperator(context.Background(), "ad\x00min")
	e := audit.Entry{
		Action: "auth.login_failed", Summary: "登录\x00失败", TargetName: "a\x00b",
		Detail: map[string]any{"note": "x\x00y", "list": []string{"p\x00q"}},
	}
	if err := recordAudit(ctx, sqlc.New(db), e); err != nil {
		t.Fatal(err)
	}
	for i, a := range db.args[0] {
		switch v := a.(type) {
		case string:
			if strings.ContainsRune(v, 0) {
				t.Fatalf("参数 %d 含 NUL: %q", i, v)
			}
		case []byte:
			if strings.ContainsRune(string(v), 0) || strings.Contains(string(v), `\u0000`) {
				t.Fatalf("detail 含 NUL: %s", v)
			}
		}
	}
}

func TestEscapeLike(t *testing.T) {
	cases := map[string]string{`abc`: `abc`, `50%`: `50\%`, `a_b`: `a\_b`, `C:\`: `C:\\`}
	for in, want := range cases {
		if got := escapeLike(in); got != want {
			t.Errorf("escapeLike(%q)=%q want %q", in, got, want)
		}
	}
}

// 触发器只能对 DELETE 放行；放行 GUC 下 UPDATE 返回 OLD 会静默吞掉修改，必须按 TG_OP 区分。
func TestAuditTriggerMigration_OnlyDeleteAllowedUnderPurge(t *testing.T) {
	b, err := os.ReadFile("../../../migrations/000029_audit_log.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "TG_OP = 'DELETE'") {
		t.Fatal("触发器必须按 TG_OP 区分：仅 DELETE 在清理放行下通过，UPDATE 永远拒绝")
	}
}
