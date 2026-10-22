package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/reqctx"
)

// 评测集成测试：需 TEST_DATABASE_URL（已执行到 000012 迁移的库），否则跳过。
// 每个用例创建独立的工作空间/Scene/评测数据，结束后清理，不影响库内其他数据。

type evalFixture struct {
	pool             *pgxpool.Pool
	wsA, wsB         int64
	sceneA, versionA int64
	datasetA         int64
	ctxA, ctxB       context.Context
	tasks            *evalTaskRepository
	results          *evalResultRepository
	leases           *evalLeaseRepository
	datasets         *evalDatasetRepository
}

func newEvalFixture(t *testing.T) *evalFixture {
	t.Helper()
	pool := testPool(t)
	ctx := context.Background()
	f := &evalFixture{pool: pool}
	sfx := fmt.Sprint(time.Now().UnixNano())

	// 夹具直接用 RLS 绕过写入
	mustExec := func(sql string, args ...any) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)"); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	queryID := func(sql string, args ...any) int64 {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)"); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return id
	}
	f.wsA = queryID(`INSERT INTO workspace (code, name, created_by) VALUES ($1, 'A', 't') RETURNING id`, "evt-a-"+sfx)
	f.wsB = queryID(`INSERT INTO workspace (code, name, created_by) VALUES ($1, 'B', 't') RETURNING id`, "evt-b-"+sfx)
	prov := queryID(`INSERT INTO provider (name, type, base_url, created_by) VALUES ($1, 'openai_compatible', 'http://x', 't') RETURNING id`, "evt-p-"+sfx)
	model := queryID(`INSERT INTO model (provider_id, name, model_id, created_by) VALUES ($1, 'm', 'm', 't') RETURNING id`, prov)
	f.sceneA = queryID(`INSERT INTO scene (workspace_id, scene_code, name, created_by) VALUES ($1, $2, 's', 't') RETURNING id`, f.wsA, "evt-"+sfx)
	f.versionA = queryID(`INSERT INTO scene_version (workspace_id, scene_id, version_no, prompt_template, model_id, created_by)
		VALUES ($1, $2, 1, '[]', $3, 't') RETURNING id`, f.wsA, f.sceneA, model)
	t.Cleanup(func() {
		for _, q := range []string{
			`DELETE FROM eval_run_result WHERE workspace_id IN ($1, $2)`,
			`DELETE FROM eval_candidate WHERE workspace_id IN ($1, $2)`,
			`DELETE FROM eval_task WHERE workspace_id IN ($1, $2)`,
			`DELETE FROM eval_dataset_item WHERE workspace_id IN ($1, $2)`,
			`DELETE FROM eval_dataset WHERE workspace_id IN ($1, $2)`,
			`DELETE FROM scene_version WHERE workspace_id IN ($1, $2)`,
			`DELETE FROM scene WHERE workspace_id IN ($1, $2)`,
			`DELETE FROM workspace WHERE id IN ($1, $2)`,
		} {
			mustExec(q, f.wsA, f.wsB)
		}
		mustExec(`DELETE FROM model WHERE id = $1`, model)
		mustExec(`DELETE FROM provider WHERE id = $1`, prov)
	})

	f.ctxA = reqctx.WithOperator(reqctx.WithWorkspace(ctx, f.wsA), "tester")
	f.ctxB = reqctx.WithOperator(reqctx.WithWorkspace(ctx, f.wsB), "tester")
	f.tasks = NewEvalTaskRepository(pool).(*evalTaskRepository)
	f.results = NewEvalResultRepository(pool).(*evalResultRepository)
	f.leases = NewEvalLeaseRepository(pool).(*evalLeaseRepository)
	f.datasets = NewEvalDatasetRepository(pool).(*evalDatasetRepository)

	ds, err := f.datasets.Create(f.ctxA, &domain.EvalDataset{SceneID: f.sceneA, Name: "ds-" + sfx, CreatedBy: "t"})
	if err != nil {
		t.Fatal(err)
	}
	f.datasetA = ds.ID
	return f
}

func (f *evalFixture) newTask(t *testing.T) (*domain.EvalTask, []domain.EvalCandidate) {
	t.Helper()
	ver := f.versionA
	task, cands, err := f.tasks.Create(f.ctxA, &domain.EvalTask{DatasetID: f.datasetA, SceneID: f.sceneA, Name: "t", TotalCount: 2, CreatedBy: "t", Config: domain.TaskConfig{Concurrency: 1, PassScore: 60}},
		[]domain.EvalCandidate{
			{Kind: domain.CandidateBaseline, Name: "基线", SceneVersionID: &ver},
			{Kind: domain.CandidateCandidate, Name: "候选"},
		})
	if err != nil {
		t.Fatal(err)
	}
	return task, cands
}

func (f *evalFixture) addItem(t *testing.T, in map[string]any) int64 {
	t.Helper()
	if _, err := f.datasets.AddItems(f.ctxA, f.datasetA, []domain.EvalItem{{Input: in, InputHash: domain.InputHash(in), CreatedBy: "t"}}); err != nil {
		t.Fatal(err)
	}
	items, err := f.datasets.ListAllItems(f.ctxA, f.datasetA, 100)
	if err != nil || len(items) == 0 {
		t.Fatal(err)
	}
	return items[len(items)-1].ID
}

func TestEvalWorkspaceIsolation(t *testing.T) {
	f := newEvalFixture(t)
	task, _ := f.newTask(t)
	if _, err := f.tasks.Get(f.ctxB, task.ID); err != domain.ErrNotFound {
		t.Fatalf("其他工作空间不应读到任务: %v", err)
	}
	if _, err := f.datasets.Get(f.ctxB, f.datasetA); err != domain.ErrNotFound {
		t.Fatalf("其他工作空间不应读到评测集: %v", err)
	}
	if list, _ := f.datasets.List(f.ctxB, nil); len(list) != 0 {
		t.Fatalf("其他工作空间评测集列表应为空: %d", len(list))
	}
}

func TestEvalItemDedupAndUpdateConflict(t *testing.T) {
	f := newEvalFixture(t)
	a := map[string]any{"q": "a"}
	n, err := f.datasets.AddItems(f.ctxA, f.datasetA, []domain.EvalItem{
		{Input: a, InputHash: domain.InputHash(a), CreatedBy: "t"},
		{Input: a, InputHash: domain.InputHash(a), CreatedBy: "t"},
	})
	if err != nil || n != 1 {
		t.Fatalf("同批重复输入应只新增 1 条: n=%d err=%v", n, err)
	}
	b := map[string]any{"q": "b"}
	idB := f.addItem(t, b)
	it := &domain.EvalItem{ID: idB, Input: a, InputHash: domain.InputHash(a)}
	if err := f.datasets.UpdateItem(f.ctxA, f.datasetA, it); err != domain.ErrConflict {
		t.Fatalf("修改后与已有条目重复应冲突: %v", err)
	}
}

func TestEvalDeleteTaskRemovesResults(t *testing.T) {
	f := newEvalFixture(t)
	task, cands := f.newTask(t)
	itemID := f.addItem(t, map[string]any{"q": "x"})
	if ok, err := f.tasks.Start(f.ctxA, task.ID); err != nil || !ok {
		t.Fatalf("启动失败: %v %v", ok, err)
	}
	if ok, err := f.results.Insert(f.ctxA, &domain.EvalResult{TaskID: task.ID, CandidateID: cands[0].ID, ItemID: itemID, Status: domain.ResultSuccess, CreatedBy: "t"}); err != nil || !ok {
		t.Fatalf("写入结果失败: %v %v", ok, err)
	}
	if err := f.tasks.Delete(f.ctxA, task.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	tx, _ := f.pool.Begin(context.Background())
	defer tx.Rollback(context.Background())
	_, _ = tx.Exec(context.Background(), "SELECT set_config('app.rls_bypass', 'on', true)")
	if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM eval_run_result WHERE task_id = $1`, task.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("删除任务后结果行应被物理删除: n=%d err=%v", n, err)
	}
	if _, err := f.tasks.Get(f.ctxA, task.ID); err != domain.ErrNotFound {
		t.Fatalf("任务应被逻辑删除: %v", err)
	}
}

func TestEvalResultIdempotentAndDroppedAfterCancel(t *testing.T) {
	f := newEvalFixture(t)
	task, cands := f.newTask(t)
	itemID := f.addItem(t, map[string]any{"q": "x"})
	r := &domain.EvalResult{TaskID: task.ID, CandidateID: cands[0].ID, ItemID: itemID, Status: domain.ResultSuccess, CreatedBy: "t"}

	// 未启动（非 running）：丢弃
	if ok, err := f.results.Insert(f.ctxA, r); err != nil || ok {
		t.Fatalf("非运行中任务不应落结果: ok=%v err=%v", ok, err)
	}
	if ok, _ := f.tasks.Start(f.ctxA, task.ID); !ok {
		t.Fatal("启动失败")
	}
	if ok, err := f.results.Insert(f.ctxA, r); err != nil || !ok {
		t.Fatalf("首次写入应成功: %v %v", ok, err)
	}
	if ok, err := f.results.Insert(f.ctxA, r); err != nil || ok {
		t.Fatalf("重复写入应被幂等忽略: %v %v", ok, err)
	}
	if ok, _ := f.tasks.Cancel(f.ctxA, task.ID); !ok {
		t.Fatal("取消失败")
	}
	r2 := &domain.EvalResult{TaskID: task.ID, CandidateID: cands[1].ID, ItemID: itemID, Status: domain.ResultSuccess, CreatedBy: "t"}
	if ok, err := f.results.Insert(f.ctxA, r2); err != nil || ok {
		t.Fatalf("取消后不应再落结果: %v %v", ok, err)
	}
	if ok, _ := f.tasks.Start(f.ctxA, task.ID); ok {
		t.Fatal("终态任务不可再启动")
	}
}

func TestEvalLeaseExclusiveAndResumable(t *testing.T) {
	f := newEvalFixture(t)
	task, _ := f.newTask(t)
	if ok, _ := f.tasks.Start(f.ctxA, task.ID); !ok {
		t.Fatal("启动失败")
	}
	ctx := context.Background()
	claimed := func(instance string) bool {
		ts, err := f.leases.Claim(ctx, instance, 30, 50)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range ts {
			if x.ID == task.ID {
				return true
			}
		}
		return false
	}
	if !claimed("inst-1") {
		t.Fatal("实例 1 应抢到任务")
	}
	if claimed("inst-2") {
		t.Fatal("租约有效期内实例 2 不应抢到同一任务")
	}
	// 租约持有者可心跳；他人不可
	if st, ok, err := f.leases.Heartbeat(f.ctxA, task.ID, "inst-1"); err != nil || !ok || st != domain.TaskRunning {
		t.Fatalf("持有者心跳应成功: %v %v %v", st, ok, err)
	}
	if _, ok, _ := f.leases.Heartbeat(f.ctxA, task.ID, "inst-2"); ok {
		t.Fatal("非持有者心跳不应成功")
	}
	// 模拟持有者崩溃：心跳过期 → 其他实例接管
	tx, _ := f.pool.Begin(ctx)
	_, _ = tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)")
	_, _ = tx.Exec(ctx, `UPDATE eval_task SET heartbeat_at = now() - interval '2 minutes' WHERE id = $1`, task.ID)
	_ = tx.Commit(ctx)
	if !claimed("inst-2") {
		t.Fatal("心跳过期后实例 2 应能接管")
	}
	if ok, _ := f.leases.Finish(f.ctxA, task.ID, "inst-1", domain.TaskCompleted, ""); ok {
		t.Fatal("旧持有者不应能收口任务")
	}
	if ok, err := f.leases.Finish(f.ctxA, task.ID, "inst-2", domain.TaskCompleted, ""); err != nil || !ok {
		t.Fatalf("新持有者收口应成功: %v %v", ok, err)
	}
}

// 评测不得污染线上日志与用量：评测仓储与执行器从不引用日志/用量写入端口，这里以库表计数兜底。
func TestEvalDoesNotTouchCallLogOrUsage(t *testing.T) {
	f := newEvalFixture(t)
	count := func() (int, int) {
		ctx := context.Background()
		tx, _ := f.pool.Begin(ctx)
		defer tx.Rollback(ctx)
		_, _ = tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)")
		var a, b int
		_ = tx.QueryRow(ctx, `SELECT count(*) FROM call_log WHERE workspace_id = $1`, f.wsA).Scan(&a)
		_ = tx.QueryRow(ctx, `SELECT count(*) FROM usage_daily_stat WHERE workspace_id = $1`, f.wsA).Scan(&b)
		return a, b
	}
	l0, u0 := count()
	task, cands := f.newTask(t)
	itemID := f.addItem(t, map[string]any{"q": "x"})
	_, _ = f.tasks.Start(f.ctxA, task.ID)
	for _, c := range cands {
		_, _ = f.results.Insert(f.ctxA, &domain.EvalResult{TaskID: task.ID, CandidateID: c.ID, ItemID: itemID, Status: domain.ResultSuccess, PromptTokens: 10, CompletionTokens: 5, CreatedBy: "t"})
	}
	if l1, u1 := count(); l1 != l0 || u1 != u0 {
		t.Fatalf("评测不应写入 call_log/usage_daily_stat: log %d→%d usage %d→%d", l0, l1, u0, u1)
	}
}
