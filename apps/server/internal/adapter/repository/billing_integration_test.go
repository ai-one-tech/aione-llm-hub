package repository

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// 计费链路：写入日志（含单价快照）→ 聚合累加 cost → 趋势 / 排行（含按费用排序）→ 日志列表/详情；
// 另验证模型单价读写（含缓存价 NULL 往返）。需 TEST_DATABASE_URL（已执行到 000025）。
func TestBillingEndToEnd(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	sfx := fmt.Sprint(time.Now().UnixNano())

	bypass := func(sql string, args ...any) (id int64) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		_, _ = tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)")
		if err := tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		_ = tx.Commit(ctx)
		return id
	}
	ws := bypass(`INSERT INTO workspace (code, name, created_by) VALUES ($1, 'bill', 't') RETURNING id`, "bill-"+sfx)
	prov := bypass(`INSERT INTO provider (workspace_id, name, type, base_url, created_by) VALUES ($1, $2, 'openai_compatible', 'http://x', 't') RETURNING id`, ws, "bill-p-"+sfx)
	t.Cleanup(func() {
		tx, _ := pool.Begin(ctx)
		defer tx.Rollback(ctx)
		_, _ = tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)")
		for _, q := range []string{`DELETE FROM call_log WHERE workspace_id = $1`, `DELETE FROM usage_daily_stat WHERE workspace_id = $1`,
			`DELETE FROM model WHERE workspace_id = $1`, `DELETE FROM provider WHERE workspace_id = $1`, `DELETE FROM workspace WHERE id = $1`} {
			_, _ = tx.Exec(ctx, q, ws)
		}
		_ = tx.Commit(ctx)
	})
	wctx := reqctx.WithOperator(reqctx.WithWorkspace(ctx, ws), "tester")

	// 模型单价读写：缓存价 NULL 往返
	models := NewModelRepository(pool)
	hit := 1.5
	m, err := models.Create(wctx, &domain.Model{ProviderID: prov, Name: "m", ModelID: "m", Capabilities: []string{}, CreatedBy: "t",
		Pricing: domain.Pricing{Input: 12, Output: 36, CacheHit: &hit}})
	if err != nil {
		t.Fatal(err)
	}
	if p := m.Pricing; p.Input != 12 || p.Output != 36 || p.CacheHit == nil || *p.CacheHit != 1.5 || p.CacheWrite != nil {
		t.Fatalf("单价往返错误: %+v", p)
	}
	m2, err := models.Update(wctx, m.ID, "m", 0, []string{}, map[string]any{}, domain.Pricing{Input: 1, Output: 2})
	if err != nil || m2.Pricing.CacheHit != nil || m2.Pricing.Input != 1 {
		t.Fatalf("更新单价/清空缓存价错误: %+v %v", m2, err)
	}

	// 写入两条同维度调用 + 一条不同模型的调用
	if err := NewPartitionManager(pool).EnsureRange(ctx, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	ev := func(model int64, cost float64, p domain.ResolvedPrice) *domain.CallEvent {
		return &domain.CallEvent{TraceID: "tr_" + sfx, EntryType: domain.EntryInvoke, WorkspaceID: ws, ApiKeyID: 1, SceneID: 10, SceneCode: "s",
			SceneVersionID: 11, VersionNo: 1, ModelID: model, PromptTokens: 1000, CompletionTokens: 500, CachedTokens: 800, CacheWriteTokens: 10,
			Cost: cost, Price: p, Status: domain.CallSuccess, CreatedAt: now}
	}
	pr := domain.ResolvedPrice{Input: 12, Output: 36, CacheHit: 1.5, CacheWrite: 12}
	logs := NewCallLogRepository(pool)
	if err := logs.WriteBatch(ctx, []*domain.CallEvent{ev(100, 0.01, pr), ev(100, 0.02, pr), ev(200, 0.5, pr)}); err != nil {
		t.Fatal(err)
	}

	usage := NewUsageRepository(pool)
	today := time.Now()
	trend, err := usage.Trend(ctx, ws, today, today, nil)
	if err != nil || len(trend) != 1 || !near(trend[0].Cost, 0.53) || trend[0].CallCount != 3 {
		t.Fatalf("趋势费用应为 0.53: %+v %v", trend, err)
	}
	byTok, err := usage.Rank(ctx, ws, "model", today, today, 10, "")
	if err != nil || len(byTok) != 2 {
		t.Fatalf("排行: %+v %v", byTok, err)
	}
	if byTok[0].KeyID != 100 { // 缺省按 token：model 100 有两次调用
		t.Fatalf("缺省应按 token 降序: %+v", byTok)
	}
	byCost, err := usage.Rank(ctx, ws, "model", today, today, 10, "cost")
	if err != nil || byCost[0].KeyID != 200 || !near(byCost[0].Cost, 0.5) || !near(byCost[1].Cost, 0.03) {
		t.Fatalf("按费用排序错误: %+v %v", byCost, err)
	}

	// 日志列表 / 详情：费用与单价快照
	items, total, err := logs.Search(ctx, port.CallLogFilter{WorkspaceID: ws, From: today.Add(-time.Hour), To: today.Add(time.Hour), Page: 1, PageSize: 20})
	if err != nil || total != 3 || len(items) != 3 {
		t.Fatalf("列表: %d %v", total, err)
	}
	var sum float64
	for _, it := range items {
		sum += it.Cost
	}
	if !near(sum, 0.53) {
		t.Fatalf("列表费用之和应为 0.53: %v", sum)
	}
	d, err := logs.Get(ctx, ws, items[0].ID)
	if err != nil || d.Price != pr || d.CachedTokens != 800 || d.CacheWriteTokens != 10 || d.Cost != items[0].Cost {
		t.Fatalf("详情快照错误: %+v %v", d, err)
	}
}
