package db

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// 集成测试：需 TEST_PG_ADMIN_URL（超级用户连接，指向任意库，如 postgres），否则跳过。
// 每个用例创建独立的库与角色，结束后清理。
type pgEnv struct {
	admin  *pgx.Conn
	base   *url.URL
	suffix string
}

func newPGEnv(t *testing.T) *pgEnv {
	t.Helper()
	raw := os.Getenv("TEST_PG_ADMIN_URL")
	if raw == "" {
		t.Skip("未设置 TEST_PG_ADMIN_URL，跳过集成测试")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return &pgEnv{admin: conn, base: u, suffix: fmt.Sprint(time.Now().UnixNano())}
}

func (e *pgEnv) exec(t *testing.T, sql string) {
	t.Helper()
	if _, err := e.admin.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// newApp 创建 NOSUPERUSER NOBYPASSRLS 的账号与其拥有的库，返回该账号的连接串。
func (e *pgEnv) newApp(t *testing.T) (dsn, dbName, role string) {
	t.Helper()
	dbName, role = "probe_db_"+e.suffix, "probe_role_"+e.suffix
	e.exec(t, fmt.Sprintf(`CREATE ROLE %s LOGIN PASSWORD 'pw1' NOSUPERUSER NOBYPASSRLS`, role))
	e.exec(t, fmt.Sprintf(`CREATE DATABASE %s OWNER %s`, dbName, role))
	t.Cleanup(func() {
		_, _ = e.admin.Exec(context.Background(), fmt.Sprintf(`DROP DATABASE IF EXISTS %s WITH (FORCE)`, dbName))
		_, _ = e.admin.Exec(context.Background(), fmt.Sprintf(`DROP ROLE IF EXISTS %s`, role))
	})
	return e.dsnFor(role, "pw1", dbName), dbName, role
}

func (e *pgEnv) dsnFor(user, pw, db string) string {
	u := *e.base
	u.User = url.UserPassword(user, pw)
	u.Path = "/" + db
	return u.String()
}

func TestProbeAppRoleEmptyDB(t *testing.T) {
	e := newPGEnv(t)
	dsn, _, _ := e.newApp(t)
	r := Probe(context.Background(), dsn)
	if !r.Connected || r.IsSuperuser || r.BypassRLS || !r.CanCreate || r.AdminTableExists || r.ServerVersionNum < MinServerVersionNum {
		t.Fatalf("空库普通账号检测结果不符: %+v", r)
	}
}

func TestProbeSuperuserDetected(t *testing.T) {
	e := newPGEnv(t)
	r := Probe(context.Background(), e.base.String())
	if !r.Connected || !r.IsSuperuser {
		t.Fatalf("应识别超级用户: %+v", r)
	}
}

func TestProbeNoCreatePrivilege(t *testing.T) {
	e := newPGEnv(t)
	dsn, dbName, role := e.newApp(t)
	// 另建一个对 public 模式无 CREATE 权限的账号（PG15+ 默认已撤销，显式撤销以兼容旧版本）
	ro := "probe_ro_" + e.suffix
	e.exec(t, fmt.Sprintf(`CREATE ROLE %s LOGIN PASSWORD 'pw2' NOSUPERUSER NOBYPASSRLS`, ro))
	t.Cleanup(func() {
		_, _ = e.admin.Exec(context.Background(), fmt.Sprintf(`DROP OWNED BY %s`, ro))
		_, _ = e.admin.Exec(context.Background(), fmt.Sprintf(`DROP ROLE IF EXISTS %s`, ro))
	})
	_ = dsn
	_ = role
	// 在目标库里撤销 public 的 CREATE（需连到该库执行）
	c, err := pgx.Connect(context.Background(), e.dsnFor(e.base.User.Username(), pw(e.base), dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(context.Background())
	if _, err := c.Exec(context.Background(), `REVOKE CREATE ON SCHEMA public FROM PUBLIC`); err != nil {
		t.Fatal(err)
	}
	r := Probe(context.Background(), e.dsnFor(ro, "pw2", dbName))
	if !r.Connected || r.CanCreate {
		t.Fatalf("无建表权限应被识别: %+v", r)
	}
}

func pw(u *url.URL) string { p, _ := u.User.Password(); return p }

func TestProbeDatabaseMissing(t *testing.T) {
	e := newPGEnv(t)
	dsn, _, role := e.newApp(t)
	missing := e.dsnFor(role, "pw1", "no_such_db_"+e.suffix)
	_ = dsn
	r := Probe(context.Background(), missing)
	if r.Connected || !r.DatabaseMissing {
		t.Fatalf("应识别数据库不存在: %+v", r)
	}
}

func TestProbeWrongPassword(t *testing.T) {
	e := newPGEnv(t)
	_, dbName, role := e.newApp(t)
	r := Probe(context.Background(), e.dsnFor(role, "bad", dbName))
	if r.Connected || r.DatabaseMissing || r.ConnectErr == nil {
		t.Fatalf("认证失败应报告连接失败: %+v", r)
	}
}

func migrationsDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.Abs("../../../migrations")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestMigrateWithProgressAndAdminDetection(t *testing.T) {
	e := newPGEnv(t)
	dsn, _, _ := e.newApp(t)
	dir := migrationsDir(t)
	want, _ := LatestVersion(dir)

	var calls [][2]int
	if err := MigrateUpWithProgress(dsn, dir, func(a, tot int) { calls = append(calls, [2]int{a, tot}) }); err != nil {
		t.Fatal(err)
	}
	if len(calls) != int(want)+1 || calls[len(calls)-1] != [2]int{int(want), int(want)} {
		t.Fatalf("进度回调不符: %v", calls)
	}
	if err := CheckMigrated(dsn, dir); err != nil {
		t.Fatal(err)
	}
	r := Probe(context.Background(), dsn)
	if !r.AdminTableExists || r.AdminCount != 0 || r.MigrationVersion != int64(want) || r.MigrationDirty {
		t.Fatalf("迁移后检测结果不符: %+v", r)
	}
	// 再次执行无变化，回调只有一次 (0,0)
	calls = nil
	if err := MigrateUpWithProgress(dsn, dir, func(a, tot int) { calls = append(calls, [2]int{a, tot}) }); err != nil || len(calls) != 1 || calls[0] != [2]int{0, 0} {
		t.Fatalf("重复迁移应无变化: err=%v calls=%v", err, calls)
	}
}

func TestMigrateDirtyNotForced(t *testing.T) {
	e := newPGEnv(t)
	dsn, dbName, _ := e.newApp(t)
	dir := migrationsDir(t)
	if err := MigrateUpWithProgress(dsn, dir, nil); err != nil {
		t.Fatal(err)
	}
	c, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(context.Background())
	if _, err := c.Exec(context.Background(), `UPDATE schema_migrations SET dirty = true`); err != nil {
		t.Fatal(err)
	}
	err = MigrateUpWithProgress(dsn, dir, nil)
	if err == nil || !errorsIs(err, ErrDirty) {
		t.Fatalf("应返回 ErrDirty: %v", err)
	}
	var dirty bool
	if err := c.QueryRow(context.Background(), `SELECT dirty FROM schema_migrations`).Scan(&dirty); err != nil || !dirty {
		t.Fatalf("不得自动修复 dirty: dirty=%v err=%v db=%s", dirty, err, dbName)
	}
}

func errorsIs(err, target error) bool { return errors.Is(err, target) }
