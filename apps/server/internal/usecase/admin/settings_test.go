package admin

import (
	"context"
	"errors"
	"strings"
	"testing"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/port"
)

type fakeSettings struct {
	vals    map[string]*port.SettingValue
	saveErr error
	saved   map[string]string
}

func newFake() *fakeSettings {
	f := &fakeSettings{vals: map[string]*port.SettingValue{}}
	add := func(key string, mode port.SettingMode, sens bool, val string) {
		f.vals[key] = &port.SettingValue{SettingDef: port.SettingDef{Key: key, Mode: mode, Sensitive: sens}, Value: val, Running: val}
	}
	add("LOG_LEVEL", port.SettingHot, false, "info")
	add("SESSION_TTL_HOURS", port.SettingHot, false, "12")
	add("LOG_RETENTION_DAYS", port.SettingHot, false, "30")
	add("DB_MAX_CONNS", port.SettingRestart, false, "10")
	add("DATABASE_URL", port.SettingRestart, true, "postgres://app:s3cret@db-prod.example.com:5432/hub")
	add("SESSION_SECRET", port.SettingRestart, true, "abcdefghijklmnop")
	add("ADMIN_ACCOUNTS", port.SettingReadOnly, true, `[{"username":"a"},{"username":"b"}]`)
	add("APP_ENV", port.SettingReadOnly, false, "local-dev")
	return f
}

func (f *fakeSettings) List() []port.SettingValue {
	out := make([]port.SettingValue, 0, len(f.vals))
	for _, v := range f.vals {
		out = append(out, *v)
	}
	return out
}

func (f *fakeSettings) Validate(key, value string) error {
	switch key {
	case "LOG_RETENTION_DAYS", "DB_MAX_CONNS", "SESSION_TTL_HOURS":
		if value == "0" || value == "" {
			return errors.New("必须大于 0")
		}
	case "SESSION_SECRET":
		if len(value) < 16 {
			return errors.New("太短")
		}
	}
	return nil
}

func (f *fakeSettings) Save(ch map[string]string) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saved = ch
	for k, v := range ch {
		f.vals[k].Value = v
	}
	return nil
}

func status(err error) int {
	if err == nil {
		return 200
	}
	return apperr.As(err).Status
}

func find(r SettingsResult, key string) SettingView {
	for _, v := range r.Items {
		if v.Key == key {
			return v
		}
	}
	return SettingView{}
}

func TestListMasksSensitive(t *testing.T) {
	r := NewSettingsUsecase(newFake()).List()
	if v := find(r, "DATABASE_URL").Value; v != "postgres://app:******@db***om:5432/hub" {
		t.Fatalf("DATABASE_URL 脱敏错误: %s", v)
	}
	if v := find(r, "SESSION_SECRET").Value; v != "ab****op" {
		t.Fatalf("SESSION_SECRET 脱敏错误: %s", v)
	}
	if v := find(r, "ADMIN_ACCOUNTS").Value; v != "2 个账号" {
		t.Fatalf("ADMIN_ACCOUNTS: %s", v)
	}
	for _, v := range r.Items {
		if strings.Contains(v.Value, "s3cret") || strings.Contains(v.Value, "abcdefghijklmnop") {
			t.Fatalf("泄露明文: %+v", v)
		}
	}
}

func TestUpdateHotAppliedAndAudited(t *testing.T) {
	f := newFake()
	u := NewSettingsUsecase(f)
	applied := map[string]string{}
	u.SetApplier(func(k, v string) { applied[k] = v })
	r, err := u.Update(context.Background(), map[string]string{"LOG_LEVEL": "debug", "SESSION_TTL_HOURS": "24"})
	if err != nil {
		t.Fatal(err)
	}
	if applied["LOG_LEVEL"] != "debug" || applied["SESSION_TTL_HOURS"] != "24" {
		t.Fatalf("即时参数应被应用: %v", applied)
	}
	if len(r.PendingRestart) != 0 {
		t.Fatalf("即时参数不应待重启: %v", r.PendingRestart)
	}
}

func TestUpdateValidationFailureSavesNothing(t *testing.T) {
	f := newFake()
	u := NewSettingsUsecase(f)
	_, err := u.Update(context.Background(), map[string]string{"LOG_LEVEL": "warn", "LOG_RETENTION_DAYS": "0"})
	if status(err) != 400 || !strings.Contains(err.Error(), "LOG_RETENTION_DAYS") || f.saved != nil {
		t.Fatalf("应整体拒绝: %v saved=%v", err, f.saved)
	}
}

func TestUpdateReadOnlyAndUnknown(t *testing.T) {
	u := NewSettingsUsecase(newFake())
	for _, k := range []string{"ADMIN_ACCOUNTS", "APP_ENV", "NOPE"} {
		if _, err := u.Update(context.Background(), map[string]string{k: "x"}); status(err) != 400 {
			t.Fatalf("%s 应 400: %v", k, err)
		}
	}
}

func TestUpdateLocked409(t *testing.T) {
	f := newFake()
	f.vals["LOG_LEVEL"].Locked = true
	_, err := NewSettingsUsecase(f).Update(context.Background(), map[string]string{"LOG_LEVEL": "debug"})
	if status(err) != 409 || f.saved != nil {
		t.Fatalf("环境变量锁定应 409: %v", err)
	}
}

func TestUpdatePendingRestartAndRevert(t *testing.T) {
	f := newFake()
	u := NewSettingsUsecase(f)
	r, err := u.Update(context.Background(), map[string]string{"DB_MAX_CONNS": "20"})
	if err != nil || !find(r, "DB_MAX_CONNS").PendingRestart || len(r.PendingRestart) != 1 {
		t.Fatalf("应标记待重启: %v %+v", err, r.PendingRestart)
	}
	r, err = u.Update(context.Background(), map[string]string{"DB_MAX_CONNS": "10"})
	if err != nil || len(r.PendingRestart) != 0 {
		t.Fatalf("改回运行值应取消待重启: %v %+v", err, r.PendingRestart)
	}
}

func TestUpdateSensitive(t *testing.T) {
	f := newFake()
	u := NewSettingsUsecase(f)
	ctx := context.Background()
	// 原样提交脱敏值 => 未修改
	if _, err := u.Update(ctx, map[string]string{"SESSION_SECRET": "ab****op"}); err != nil || f.saved != nil {
		t.Fatalf("脱敏值原样提交应视为未改: %v %v", err, f.saved)
	}
	// 残缺占位 => 400
	if _, err := u.Update(ctx, map[string]string{"DATABASE_URL": "postgres://app:******@db-new:5432/hub"}); status(err) != 400 || f.saved != nil {
		t.Fatalf("残缺占位应 400: %v", err)
	}
	// 完整新值 + 连通 => 保存
	pinged := ""
	u.SetDBPinger(func(_ context.Context, url string) error { pinged = url; return nil })
	newURL := "postgres://app:newpw@db-new.example.com:5432/hub"
	r, err := u.Update(ctx, map[string]string{"DATABASE_URL": newURL})
	if err != nil || pinged != newURL || f.saved["DATABASE_URL"] != newURL {
		t.Fatalf("完整新值应保存: %v", err)
	}
	if v := find(r, "DATABASE_URL"); v.Value != "postgres://app:******@db***om:5432/hub" || !v.PendingRestart {
		t.Fatalf("保存后应脱敏回显并待重启: %+v", v)
	}
	// 不可连通 => 400，原值不变
	f.saved = nil
	u.SetDBPinger(func(context.Context, string) error { return errors.New("refused") })
	if _, err := u.Update(ctx, map[string]string{"DATABASE_URL": "postgres://x:y@z.example.com/d"}); status(err) != 400 || f.saved != nil {
		t.Fatalf("不可连通应 400: %v", err)
	}
	// SESSION_SECRET 变更后提示
	r, err = u.Update(ctx, map[string]string{"SESSION_SECRET": "0123456789abcdefXYZ"})
	if err != nil || len(r.Notices) == 0 {
		t.Fatalf("应提示会话失效: %v %v", err, r.Notices)
	}
}

func TestUpdateSaveFailure(t *testing.T) {
	f := newFake()
	f.saveErr = errors.New("read-only fs")
	u := NewSettingsUsecase(f)
	applied := false
	u.SetApplier(func(string, string) { applied = true })
	_, err := u.Update(context.Background(), map[string]string{"LOG_LEVEL": "debug"})
	if status(err) != 500 || applied || f.vals["LOG_LEVEL"].Value != "info" {
		t.Fatalf("落盘失败应 500 且运行值不变: %v", err)
	}
}
