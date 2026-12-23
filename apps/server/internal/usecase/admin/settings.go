package admin

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/audit"
	"aione-llm-hub/server/internal/pkg/mask"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

const (
	keyDatabaseURL   = "DATABASE_URL"
	keySessionSecret = "SESSION_SECRET"
)

// SettingView 对外展示的参数视图；敏感参数的 Value 已脱敏。
type SettingView struct {
	Key            string
	Group          string
	Label          string
	Kind           string
	Mode           port.SettingMode
	Options        []string
	Sensitive      bool
	Value          string
	Default        string
	Source         string
	Locked         bool // 由环境变量控制
	ReadOnly       bool // 页面不可编辑（只读项或被环境变量锁定）
	PendingRestart bool
}

// SettingsResult 设置列表与待重启信息。
type SettingsResult struct {
	Items          []SettingView
	PendingRestart []string
	Notices        []string
}

// SettingsUsecase 系统设置：校验、持久化、即时参数热更新。
type SettingsUsecase struct {
	store   port.SettingsStore
	mu      sync.Mutex // 串行化更新
	applier func(key, value string)
	pinger  func(ctx context.Context, url string) error
	rec     port.AuditRecorder
}

// WithAudit 注入审计记录器。
func (u *SettingsUsecase) WithAudit(rec port.AuditRecorder) *SettingsUsecase {
	u.rec = rec
	return u
}

func NewSettingsUsecase(store port.SettingsStore) *SettingsUsecase {
	return &SettingsUsecase{store: store}
}

// SetApplier 注入即时生效参数的应用函数。
func (u *SettingsUsecase) SetApplier(f func(key, value string)) { u.applier = f }

// SetDBPinger 注入数据库连通性检查（保存 DATABASE_URL 前调用）。
func (u *SettingsUsecase) SetDBPinger(f func(ctx context.Context, url string) error) { u.pinger = f }

func display(v port.SettingValue, raw string) string {
	if raw == "" {
		return ""
	}
	switch v.Key {
	case keyDatabaseURL:
		return mask.DatabaseURL(raw)
	case keySessionSecret:
		return mask.Secret(raw)
	}
	return raw
}

func (u *SettingsUsecase) List() SettingsResult {
	vals := u.store.List()
	res := SettingsResult{Items: make([]SettingView, 0, len(vals))}
	for _, v := range vals {
		pending := v.Mode == port.SettingRestart && v.Value != v.Running
		def := v.Default
		if v.Sensitive {
			def = ""
		}
		res.Items = append(res.Items, SettingView{
			Key: v.Key, Group: v.Group, Label: v.Label, Kind: v.Kind, Mode: v.Mode, Options: v.Options,
			Sensitive: v.Sensitive, Value: display(v, v.Value), Default: def, Source: v.Source,
			Locked: v.Locked, ReadOnly: v.Mode == port.SettingReadOnly || v.Locked, PendingRestart: pending,
		})
		if pending {
			res.PendingRestart = append(res.PendingRestart, v.Key)
			if v.Key == keySessionSecret {
				res.Notices = append(res.Notices, "SESSION_SECRET 已修改，重启后所有现有会话失效，需要重新登录")
			}
		}
	}
	return res
}

// Update 批量修改：先整体校验再落盘，任一失败则全部不保存。
func (u *SettingsUsecase) Update(ctx context.Context, values map[string]string) (SettingsResult, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	cur := map[string]port.SettingValue{}
	for _, v := range u.store.List() {
		cur[v.Key] = v
	}

	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var badKeys []string
	for _, k := range keys {
		v, ok := cur[k]
		if !ok {
			badKeys = append(badKeys, k+"（未知参数）")
		} else if v.Mode == port.SettingReadOnly {
			badKeys = append(badKeys, k+"（只读）")
		}
	}
	if len(badKeys) > 0 {
		return SettingsResult{}, apperr.BadRequest("以下参数不可修改：" + strings.Join(badKeys, "、"))
	}

	changes := map[string]string{}
	var problems, locked []string
	for _, k := range keys {
		v := cur[k]
		val := strings.TrimSpace(values[k])
		if v.Sensitive {
			if val == display(v, v.Value) {
				continue // 回显的脱敏值原样提交，视为未修改
			}
			if hasPlaceholder(k, val) {
				problems = append(problems, k+": 含脱敏占位符，请填写完整的新值")
				continue
			}
		} else if val == v.Value {
			continue
		}
		if v.Locked {
			locked = append(locked, k)
			continue
		}
		if err := u.store.Validate(k, val); err != nil {
			problems = append(problems, k+": "+err.Error())
			continue
		}
		changes[k] = val
	}
	if len(locked) > 0 {
		return SettingsResult{}, apperr.Conflict("以下参数由环境变量控制，需在部署侧修改：" + strings.Join(locked, "、"))
	}
	if len(problems) > 0 {
		return SettingsResult{}, apperr.BadRequest(strings.Join(problems, "；"))
	}
	if len(changes) == 0 {
		return u.List(), nil
	}
	if url, ok := changes[keyDatabaseURL]; ok && u.pinger != nil {
		if err := u.pinger(ctx, url); err != nil {
			return SettingsResult{}, apperr.BadRequest(keyDatabaseURL + ": 数据库连接失败，原值未修改").Wrap(err)
		}
	}

	// 先落盘，成功后再改运行值，失败时运行值不变
	if err := u.store.Save(changes); err != nil {
		return SettingsResult{}, apperr.New(http.StatusInternalServerError, "settings_not_writable",
			"保存失败，请检查配置目录（ENV_DIR）是否可写").Wrap(err)
	}
	for k, val := range changes {
		if cur[k].Mode == port.SettingHot && u.applier != nil {
			u.applier(k, val)
		}
	}
	u.audit(ctx, cur, changes)
	return u.List(), nil
}

// audit 记录操作人与变更；敏感参数只记键名。
func (u *SettingsUsecase) audit(ctx context.Context, cur map[string]port.SettingValue, changes map[string]string) {
	var plain, secret []string
	for k, val := range changes {
		if cur[k].Sensitive {
			secret = append(secret, k)
			continue
		}
		plain = append(plain, fmt.Sprintf("%s: %s -> %s", k, cur[k].Value, val))
	}
	sort.Strings(plain)
	sort.Strings(secret)
	slog.Info("系统设置已修改", "operator", reqctx.Operator(ctx), "changes", plain, "sensitive_keys", secret)

	// 审计：敏感参数只记键名，不记新旧值
	values := map[string]any{}
	for k, val := range changes {
		if !cur[k].Sensitive {
			values[k] = map[string]any{"from": cur[k].Value, "to": val}
		}
	}
	changed := make([]string, 0, len(changes))
	for k := range changes {
		changed = append(changed, k)
	}
	sort.Strings(changed)
	emitAudit(ctx, u.rec, audit.Entry{
		Action: audit.ActionSettingUpdate, TargetType: "setting", TargetName: strings.Join(changed, ","),
		Summary: "修改系统设置：" + strings.Join(changed, "、"),
		Detail:  map[string]any{"changedSettings": changed, "values": values, "maskedSettings": secret},
	})
}

func hasPlaceholder(key, val string) bool {
	switch key {
	case keyDatabaseURL:
		return mask.HasURLPlaceholder(val)
	case keySessionSecret:
		return mask.HasSecretPlaceholder(val)
	}
	return false
}
