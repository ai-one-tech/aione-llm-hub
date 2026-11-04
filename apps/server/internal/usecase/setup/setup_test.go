package setup

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/port"
)

type fakeSession struct {
	be        *fakeBackend
	reset     bool
	seeded    bool
	activated bool
	closed    bool
}

func (s *fakeSession) Reset(context.Context) error {
	s.reset = true
	s.be.order = append(s.be.order, "reset")
	return s.be.resetErr
}

func (s *fakeSession) SeedAdmin(_ context.Context, u, h string) error {
	s.be.seedUser, s.be.seedHash = u, h
	s.seeded = true
	s.be.order = append(s.be.order, "seed")
	return s.be.seedErr
}
func (s *fakeSession) Activate(context.Context, string) error {
	s.activated = s.be.activateErr == nil
	return s.be.activateErr
}
func (s *fakeSession) Close() { s.closed = true }

type fakeBackend struct {
	mu          sync.Mutex
	probe       port.DBProbeResult
	probedDSN   []string
	cfgErr      error
	secret      string
	migrateErr  error
	connectErr  error
	seedErr     error
	persistErr  error
	activateErr error
	block       chan struct{} // 非空时 Probe 阻塞，用于并发测试
	seedUser    string
	seedHash    string
	persisted   [2]string
	sess        *fakeSession
	migrated    bool
	resetErr    error
	order       []string // 记录 reset / migrate / seed 的先后顺序
}

func okProbe() port.DBProbeResult {
	return port.DBProbeResult{Connected: true, ServerVersionNum: 160000, CanCreate: true}
}

func (b *fakeBackend) Probe(_ context.Context, dsn string) port.DBProbeResult {
	b.mu.Lock()
	b.probedDSN = append(b.probedDSN, dsn)
	ch := b.block
	b.mu.Unlock()
	if ch != nil {
		<-ch
	}
	return b.probe
}
func (b *fakeBackend) ConfigWritable() error        { return b.cfgErr }
func (b *fakeBackend) CurrentSessionSecret() string { return b.secret }
func (b *fakeBackend) CurrentEmail() EmailInput     { return EmailInput{} }
func (b *fakeBackend) Migrate(_ string, cb func(a, t int)) error {
	b.order = append(b.order, "migrate")
	cb(1, 2)
	cb(2, 2)
	b.migrated = b.migrateErr == nil
	return b.migrateErr
}
func (b *fakeBackend) Connect(context.Context, string) (Session, error) {
	if b.connectErr != nil {
		return nil, b.connectErr
	}
	b.sess = &fakeSession{be: b}
	return b.sess, nil
}
func (b *fakeBackend) Persist(dsn, sec string, _ map[string]string) error {
	b.persisted = [2]string{dsn, sec}
	return b.persistErr
}

func remote() Input {
	return Input{AdminUsername: "root1", AdminPassword: "password123", DBType: DBRemote,
		Host: "db.example.com", Port: 5432, User: "app", Password: "p@ss/w:rd", Database: "hub"}
}

func find(res TestResult, name string) *Check {
	for i := range res.Checks {
		if res.Checks[i].Name == name {
			return &res.Checks[i]
		}
	}
	return nil
}

func TestTestAllPass(t *testing.T) {
	be := &fakeBackend{probe: okProbe()}
	res, err := New(be, "", false).Test(context.Background(), remote())
	if err != nil || !res.OK {
		t.Fatalf("应全部通过: %+v err=%v", res, err)
	}
	if !strings.Contains(be.probedDSN[0], "sslmode=prefer") || !strings.Contains(be.probedDSN[0], "db.example.com:5432") {
		t.Fatalf("连接串不符: %s", be.probedDSN[0])
	}
}

func TestTestFailures(t *testing.T) {
	cases := []struct {
		name  string
		probe func(*port.DBProbeResult)
		cfg   error
		check string
	}{
		{"连接失败", func(r *port.DBProbeResult) {
			*r = port.DBProbeResult{ConnectErr: errors.New("password=p@ss/w:rd refused")}
		}, nil, "connection"},
		{"库不存在", func(r *port.DBProbeResult) { *r = port.DBProbeResult{DatabaseMissing: true} }, nil, "connection"},
		{"版本过低", func(r *port.DBProbeResult) { r.ServerVersionNum = 120000 }, nil, "version"},
		{"超级用户", func(r *port.DBProbeResult) { r.IsSuperuser = true }, nil, "role"},
		{"绕过RLS", func(r *port.DBProbeResult) { r.BypassRLS = true }, nil, "role"},
		{"无建表权限", func(r *port.DBProbeResult) { r.CanCreate = false }, nil, "privilege"},
		{"配置目录不可写", func(*port.DBProbeResult) {}, errors.New("read-only"), "config"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := okProbe()
			c.probe(&p)
			res, err := New(&fakeBackend{probe: p, cfgErr: c.cfg}, "", false).Test(context.Background(), remote())
			if err != nil || res.OK {
				t.Fatalf("应失败: %+v", res)
			}
			if ck := find(res, c.check); ck == nil || ck.Status != CheckFail {
				t.Fatalf("%s 应为 fail: %+v", c.check, res.Checks)
			}
			for _, ck := range res.Checks {
				if strings.Contains(ck.Message, "p@ss/w:rd") {
					t.Fatalf("消息泄露密码: %s", ck.Message)
				}
			}
		})
	}
}

func TestTestExistingStructureWithoutAdminIsWarning(t *testing.T) {
	p := okProbe()
	p.AdminTableExists, p.MigrationTable = true, true
	res, _ := New(&fakeBackend{probe: p}, "", false).Test(context.Background(), remote())
	if !res.OK || find(res, "state").Status != CheckWarn {
		t.Fatalf("已迁移无管理员应为警告且可继续: %+v", res)
	}
}

func TestInputValidation(t *testing.T) {
	u := New(&fakeBackend{probe: okProbe()}, "", false)
	bad := []func(*Input){
		func(i *Input) { i.Host = "" },
		func(i *Input) { i.Host = "a/b" },
		func(i *Input) { i.Port = 0 },
		func(i *Input) { i.Port = 70000 },
		func(i *Input) { i.Database = "" },
		func(i *Input) { i.SSLMode = "bogus" },
		func(i *Input) { i.DBType = "x" },
		func(i *Input) { i.DBType = DBLocal }, // 未提供内置库
	}
	for n, f := range bad {
		in := remote()
		f(&in)
		_, err := u.Test(context.Background(), in)
		if apperr.As(err).Status != 400 {
			t.Fatalf("用例 %d 应返回 400: %v", n, err)
		}
	}
	in := remote()
	in.AdminPassword = "short"
	if apperr.As(u.Initialize(in)).Status != 400 {
		t.Fatal("弱密码应 400")
	}
	in = remote()
	in.AdminUsername = "-bad"
	if apperr.As(u.Initialize(in)).Status != 400 {
		t.Fatal("非法用户名应 400")
	}
}

func TestLocalIgnoresRequestFields(t *testing.T) {
	be := &fakeBackend{probe: okProbe()}
	u := New(be, "postgres://app:pw@pg:5432/hub?sslmode=disable", false)
	in := Input{DBType: DBLocal, Host: "evil.example.com", Port: 1, User: "x", Password: "y", Database: "z"}
	if _, err := u.Test(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if len(be.probedDSN) != 1 || be.probedDSN[0] != "postgres://app:pw@pg:5432/hub?sslmode=disable" {
		t.Fatalf("local 必须只使用部署提供的连接串: %v", be.probedDSN)
	}
	if !u.Status().LocalDatabaseAvailable {
		t.Fatal("状态应报告本地库可用")
	}
}

func TestTestSingleConcurrency(t *testing.T) {
	be := &fakeBackend{probe: okProbe(), block: make(chan struct{})}
	u := New(be, "", false)
	done := make(chan struct{})
	go func() { _, _ = u.Test(context.Background(), remote()); close(done) }()
	for i := 0; i < 200; i++ { // 等第一个检测进入 Probe
		be.mu.Lock()
		n := len(be.probedDSN)
		be.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	_, err := u.Test(context.Background(), remote())
	if apperr.As(err).Status != 429 {
		t.Fatalf("并发检测应返回 429: %v", err)
	}
	close(be.block)
	<-done
}

func waitDone(t *testing.T, u *Usecase) Status {
	t.Helper()
	for i := 0; i < 400; i++ {
		if s := u.Status(); s.State == StateDone || s.State == StateFailed {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("初始化超时")
	return Status{}
}

func TestInitializeSuccess(t *testing.T) {
	be := &fakeBackend{probe: okProbe()}
	u := New(be, "", false)
	if err := u.Initialize(remote()); err != nil {
		t.Fatal(err)
	}
	s := waitDone(t, u)
	if s.State != StateDone || s.MigrationApplied != 2 || s.MigrationTotal != 2 {
		t.Fatalf("应成功: %+v", s)
	}
	if be.seedUser != "root1" || be.seedHash == "" || strings.Contains(be.seedHash, "password123") {
		t.Fatalf("管理员应以哈希写入: %q %q", be.seedUser, be.seedHash)
	}
	if len(be.persisted[1]) < 32 {
		t.Fatalf("应生成不少于 32 位的会话密钥: %q", be.persisted[1])
	}
	if !be.sess.activated {
		t.Fatal("应已激活")
	}
	// 完成后再次提交冲突
	if apperr.As(u.Initialize(remote())).Status != 409 {
		t.Fatal("完成后应冲突")
	}
}

func TestInitializeReusesExistingSessionSecret(t *testing.T) {
	be := &fakeBackend{probe: okProbe(), secret: "existing-secret-0123456789"}
	u := New(be, "", false)
	_ = u.Initialize(remote())
	waitDone(t, u)
	if be.persisted[1] != "existing-secret-0123456789" {
		t.Fatalf("应沿用已有密钥: %q", be.persisted[1])
	}
}

func TestInitializeFailurePaths(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeBackend)
		phase string
	}{
		{"绕过检测直接提交超级用户", func(b *fakeBackend) { b.probe.IsSuperuser = true }, PhaseValidating},
		{"连接失败", func(b *fakeBackend) { b.connectErr = errors.New("boom p@ss/w:rd") }, PhaseConnecting},
		{"迁移失败", func(b *fakeBackend) { b.migrateErr = errors.New("migrate boom") }, PhaseMigrating},
		{"写管理员失败", func(b *fakeBackend) { b.seedErr = ErrInitialized }, PhaseSeeding},
		{"持久化失败", func(b *fakeBackend) { b.persistErr = errors.New("disk full") }, PhasePersisting},
		{"激活失败", func(b *fakeBackend) { b.activateErr = errors.New("partition") }, PhaseActivating},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			be := &fakeBackend{probe: okProbe()}
			c.setup(be)
			u := New(be, "", false)
			if err := u.Initialize(remote()); err != nil {
				t.Fatal(err)
			}
			s := waitDone(t, u)
			if s.State != StateFailed || s.Phase != c.phase {
				t.Fatalf("应在 %s 阶段失败: %+v", c.phase, s)
			}
			if strings.Contains(s.Message, "p@ss/w:rd") {
				t.Fatalf("失败信息泄露密码: %s", s.Message)
			}
			if c.phase == PhaseValidating && (be.migrated || be.sess != nil) {
				t.Fatal("校验失败不得连接或迁移")
			}
			if be.sess != nil && !be.sess.closed {
				t.Fatal("失败后应关闭会话")
			}
			// 失败后可重试
			be2 := &fakeBackend{probe: okProbe()}
			u.be = be2
			if err := u.Initialize(remote()); err != nil {
				t.Fatalf("失败后应允许重试: %v", err)
			}
			if s := waitDone(t, u); s.State != StateDone {
				t.Fatalf("重试应成功: %+v", s)
			}
		})
	}
}

func TestInitializeConcurrentSubmitConflict(t *testing.T) {
	be := &fakeBackend{probe: okProbe(), block: make(chan struct{})}
	u := New(be, "", false)
	if err := u.Initialize(remote()); err != nil {
		t.Fatal(err)
	}
	if apperr.As(u.Initialize(remote())).Status != 409 {
		t.Fatal("执行中重复提交应冲突")
	}
	close(be.block)
	waitDone(t, u)
}

func TestPrefillFromConfiguredDatabaseURL(t *testing.T) {
	be := &fakeBackend{probe: okProbe(), secret: "existing-secret-0123456789"}
	u := New(be, "", false)
	u.SetPrefill("postgres://app:realpw@db.example.com:5433/hub?sslmode=require")

	st := u.Status()
	if st.Prefill == nil || st.Prefill.Host != "db.example.com" || st.Prefill.Port != 5433 ||
		st.Prefill.User != "app" || st.Prefill.Password != "realpw" || st.Prefill.Database != "hub" || st.Prefill.SSLMode != "require" {
		t.Fatalf("回填信息不符: %+v", st.Prefill)
	}
	if st.SessionSecret != "existing-secret-0123456789" {
		t.Fatalf("应回填已有会话密钥: %q", st.SessionSecret)
	}
	// 未配置或无法解析的连接串不回填
	u2 := New(be, "", false)
	u2.SetPrefill("not a url")
	if u2.Status().Prefill != nil {
		t.Fatal("无法解析的连接串不应回填")
	}
}

func TestSessionSecretResolution(t *testing.T) {
	cur := "existing-secret-0123456789"
	cases := []struct {
		name, in, current string
		want              string // 空表示随机生成（≥32 位）
		bad               bool
	}{
		{"留空沿用已有值", "", cur, cur, false},
		{"留空且无已有值则随机生成", "", "", "", false},
		{"自定义值", "my-custom-secret-123", cur, "my-custom-secret-123", false},
		{"自定义值过短", "short", cur, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := New(&fakeBackend{probe: okProbe(), secret: c.current}, "", false)
			got, err := u.resolveSessionSecret(c.in)
			if c.bad {
				if apperr.As(err).Status != 400 {
					t.Fatalf("应 400: %v", err)
				}
				return
			}
			if err != nil || (c.want != "" && got != c.want) || (c.want == "" && len(got) < 32) {
				t.Fatalf("结果不符: %q %v", got, err)
			}
		})
	}
}

func existing() port.DBProbeResult {
	p := okProbe()
	p.AdminTableExists, p.MigrationTable, p.AdminCount = true, true, 1
	return p
}

func TestTestExistingDataRequiresChoice(t *testing.T) {
	u := New(&fakeBackend{probe: existing()}, "", false)
	res, err := u.Test(context.Background(), remote())
	if err != nil || !res.OK || !res.ExistingData || res.DatabaseName != "hub" || res.MigrationDirty {
		t.Fatalf("已初始化库应标记 ExistingData 并给出库名: %+v err=%v", res, err)
	}
	if find(res, "state").Status != CheckWarn {
		t.Fatalf("state 应为 warn: %+v", res.Checks)
	}
	if clean, _ := New(&fakeBackend{probe: okProbe()}, "", false).Test(context.Background(), remote()); clean.ExistingData || clean.DatabaseName != "" {
		t.Fatalf("空库不应标记 ExistingData，也不应返回库名: %+v", clean)
	}
}

func TestDirtyOnlyAllowsReset(t *testing.T) {
	p := okProbe()
	p.MigrationTable, p.MigrationDirty = true, true
	u := New(&fakeBackend{probe: p}, "", false)
	res, _ := u.Test(context.Background(), remote())
	if !res.ExistingData || !res.MigrationDirty || !res.OK {
		t.Fatalf("dirty 应标记 ExistingData/MigrationDirty，且可选择清空: %+v", res)
	}
	in := remote()
	in.ExistingDataAction = ActionSkip
	if res, _ = u.Test(context.Background(), in); res.OK || find(res, "state").Status != CheckFail {
		t.Fatalf("dirty 时跳过应失败: %+v", res)
	}
}

func TestInitializeExistingDataWithoutChoiceFails(t *testing.T) {
	be := &fakeBackend{probe: existing()}
	u := New(be, "", false)
	if err := u.Initialize(remote()); err != nil {
		t.Fatal(err)
	}
	s := waitDone(t, u)
	if s.State != StateFailed || s.Phase != PhaseValidating || be.sess != nil || be.migrated {
		t.Fatalf("已初始化且未选择应在校验阶段失败，不得连接/迁移: %+v", s)
	}
}

func TestInitializeSkip(t *testing.T) {
	be := &fakeBackend{probe: existing()}
	u := New(be, "", false)
	in := remote()
	in.ExistingDataAction = ActionSkip
	if err := u.Initialize(in); err != nil {
		t.Fatal(err)
	}
	if s := waitDone(t, u); s.State != StateDone {
		t.Fatalf("跳过应成功: %+v", s)
	}
	if be.sess.seeded || be.sess.reset {
		t.Fatal("跳过不得清空数据，也不得创建管理员")
	}
	if !be.migrated || !be.sess.activated || be.persisted[0] == "" {
		t.Fatal("跳过仍应应用未执行的迁移、保存配置并激活")
	}
}

func TestInitializeResetOrderAndConfirm(t *testing.T) {
	be := &fakeBackend{probe: existing()}
	u := New(be, "", false)
	in := remote()
	in.ExistingDataAction = ActionReset
	if apperr.As(u.Initialize(in)).Status != 400 {
		t.Fatal("未输入库名确认应 400")
	}
	in.ResetConfirm = "wrong"
	if apperr.As(u.Initialize(in)).Status != 400 {
		t.Fatal("库名不一致应 400")
	}
	if be.sess != nil || len(be.probedDSN) != 0 {
		t.Fatal("确认失败时不得连接数据库")
	}
	in.ResetConfirm = "hub"
	if err := u.Initialize(in); err != nil {
		t.Fatal(err)
	}
	if s := waitDone(t, u); s.State != StateDone {
		t.Fatalf("清空重新初始化应成功: %+v", s)
	}
	if got := strings.Join(be.order, ","); got != "reset,migrate,seed" {
		t.Fatalf("顺序必须为 清空 → 迁移 → 创建管理员: %s", got)
	}
}

func TestInitializeResetWorksOnDirtyAndReportsFailure(t *testing.T) {
	p := okProbe()
	p.MigrationTable, p.MigrationDirty = true, true
	be := &fakeBackend{probe: p, resetErr: errors.New("permission denied")}
	u := New(be, "", false)
	in := remote()
	in.ExistingDataAction, in.ResetConfirm = ActionReset, "hub"
	if err := u.Initialize(in); err != nil {
		t.Fatal(err)
	}
	s := waitDone(t, u)
	if s.State != StateFailed || s.Phase != PhaseResetting || be.migrated {
		t.Fatalf("清空失败应在 resetting 阶段停止且不迁移: %+v", s)
	}
}

func TestInvalidExistingDataAction(t *testing.T) {
	in := remote()
	in.ExistingDataAction = "drop"
	if apperr.As(New(&fakeBackend{probe: okProbe()}, "", false).Initialize(in)).Status != 400 {
		t.Fatal("非法的处理方式应 400")
	}
}

func TestValidateEmail(t *testing.T) {
	ok := EmailInput{Endpoint: "https://api.resend.com", APIKey: "k", FromAddress: "noreply@example.com"}
	cases := []struct {
		name string
		in   EmailInput
		ok   bool
	}{
		{"全空", EmailInput{}, true},
		{"仅发件人名称", EmailInput{FromName: "Hub"}, true},
		{"齐全", ok, true},
		{"缺 Key", EmailInput{Endpoint: ok.Endpoint, FromAddress: ok.FromAddress}, false},
		{"地址非法", EmailInput{Endpoint: "ftp://x", APIKey: "k", FromAddress: ok.FromAddress}, false},
		{"发件人非法", EmailInput{Endpoint: ok.Endpoint, APIKey: "k", FromAddress: "bad"}, false},
	}
	for _, c := range cases {
		if err := validateEmail(c.in); (err == nil) != c.ok {
			t.Errorf("%s: err=%v", c.name, err)
		}
	}
}
