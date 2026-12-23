package repository

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"aione-llm-hub/server/internal/pkg/audit"
)

const sqlcDir = "../../infra/db/sqlc"

var (
	sqlcQueryRe  = regexp.MustCompile("(?s)const \\w+ = `-- name: (\\w+) :\\w+\\n(.*?)`")
	sqlCommentRe = regexp.MustCompile(`--[^\n]*`)
	sqlWriteRe   = regexp.MustCompile(`(?i)\b(INSERT\s+INTO|UPDATE\s|DELETE\s+FROM)\b`)
)

// writeQueries 返回 sqlc 生成代码中所有写库查询名。
func writeQueries(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(sqlcDir, "*.sql.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("找不到 sqlc 生成文件: %v", err)
	}
	var out []string
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, m := range sqlcQueryRe.FindAllStringSubmatch(string(b), -1) {
			if sqlWriteRe.MatchString(sqlCommentRe.ReplaceAllString(m[2], "")) {
				out = append(out, m[1])
			}
		}
	}
	sort.Strings(out)
	return out
}

func TestAuditRegistry_CoversAllWriteQueries(t *testing.T) {
	var missing []string
	for _, q := range writeQueries(t) {
		if _, ok := audit.Registry[q]; !ok {
			missing = append(missing, q)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("以下写库查询未在 audit.Registry 登记（请选择“审计”或“豁免并写理由”）: %v", missing)
	}
}

func TestAuditRegistry_NoStaleEntries(t *testing.T) {
	have := map[string]bool{}
	for _, q := range writeQueries(t) {
		have[q] = true
	}
	for name := range audit.Registry {
		if !have[name] {
			t.Errorf("登记表中的 %s 在 sqlc 中不存在或不再是写查询，请删除", name)
		}
	}
}

func TestAuditRegistry_ExemptHaveReasonAndAuditedHaveAction(t *testing.T) {
	for name, p := range audit.Registry {
		if p.Audited && p.Action == "" {
			t.Errorf("%s: 审计项必须填写 Action", name)
		}
		if !p.Audited && strings.TrimSpace(p.Reason) == "" {
			t.Errorf("%s: 豁免项必须填写 Reason", name)
		}
	}
}

// 对每个“审计”项：仓储层必须存在调用它的函数，且该函数体内调用了 recordAudit / auditAffected。
func TestAuditRegistry_AuditedQueriesRecord(t *testing.T) {
	callers := map[string][]*ast.FuncDecl{}
	fset := token.NewFileSet()
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				if ce, ok := n.(*ast.CallExpr); ok {
					if se, ok := ce.Fun.(*ast.SelectorExpr); ok {
						if p, ok := audit.Registry[se.Sel.Name]; ok && p.Audited {
							callers[se.Sel.Name] = append(callers[se.Sel.Name], fd)
						}
					}
				}
				return true
			})
		}
	}
	for name, p := range audit.Registry {
		if !p.Audited {
			continue
		}
		fns := callers[name]
		if len(fns) == 0 {
			t.Errorf("%s 登记为审计，但仓储层没有调用它的函数", name)
			continue
		}
		for _, fd := range fns {
			if !callsRecordAudit(fd) {
				t.Errorf("%s 在函数 %s 中被调用，但该函数没有调用 recordAudit/auditAffected", name, fd.Name.Name)
			}
		}
	}
}

func callsRecordAudit(fd *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if ce, ok := n.(*ast.CallExpr); ok {
			if id, ok := ce.Fun.(*ast.Ident); ok && (id.Name == "recordAudit" || id.Name == "auditAffected") {
				found = true
			}
		}
		return !found
	})
	return found
}

// 非 sqlc 的手写写库 SQL 只允许出现在调用日志仓储（日志表按要求不审计）。
func TestNoRawWriteSQLOutsideSqlcExceptCallLog(t *testing.T) {
	re := regexp.MustCompile(`(?i)(INSERT INTO|UPDATE [a-z_]+ SET|DELETE FROM)`)
	roots := []string{"../../../adapter", "../../../usecase", "../../../../cmd"}
	for _, root := range roots {
		_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			if filepath.Base(path) == "calllog.go" {
				return nil
			}
			b, _ := os.ReadFile(path)
			if re.Match(b) {
				t.Errorf("%s 含手写写库 SQL：请改用 sqlc 查询并登记审计，或在本测试中说明豁免理由", path)
			}
			return nil
		})
	}
}
