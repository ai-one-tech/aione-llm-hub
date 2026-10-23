package eval

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/port"
)

// Runner 执行一个已被调度器抢占的评测任务：回放 → 评分 → 幂等落结果。
// 评测调用不经过网关，不写调用日志与用量统计。
type Runner struct {
	tasks    port.EvalTaskRepository
	datasets port.EvalDatasetRepository
	results  port.EvalResultRepository
	leases   port.EvalLeaseRepository
	logs     port.EvalLogSource
	inv      Invoker
	limits   Limits

	HeartbeatEvery time.Duration
	log            *slog.Logger
}

func NewRunner(tasks port.EvalTaskRepository, datasets port.EvalDatasetRepository, results port.EvalResultRepository,
	leases port.EvalLeaseRepository, logs port.EvalLogSource, inv Invoker, limits Limits) *Runner {
	return &Runner{
		tasks: tasks, datasets: datasets, results: results, leases: leases, logs: logs, inv: inv, limits: limits,
		HeartbeatEvery: 10 * time.Second, log: slog.Default(),
	}
}

// authFailLimit 同一配置连续出现这么多次鉴权失败且无一成功，视为不可恢复错误。
const authFailLimit = 5

type unit struct {
	cand domain.EvalCandidate
	item domain.EvalItem
}

// fatalError 不可恢复错误：任务置为失败。
type fatalError struct{ msg string }

func (e *fatalError) Error() string { return e.msg }

// Run 执行任务直到完成、被取消或租约丢失。返回 nil 表示已收口（完成/失败/取消/租约丢失）。
func (r *Runner) Run(ctx context.Context, task domain.EvalTask, instance string) error {
	ctx = reqctx.WithOperator(reqctx.WithWorkspace(ctx, task.WorkspaceID), task.CreatedBy)
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var lost atomic.Bool // 取消或租约丢失
	go r.heartbeat(runCtx, cancel, &lost, task.ID, instance)

	err := r.execute(runCtx, task)
	cancel()
	if lost.Load() {
		return nil // 已被取消/接管，不再收口
	}
	if ctx.Err() != nil {
		return ctx.Err() // 进程关闭：保持 running，由心跳过期后接管续跑
	}
	status, msg := domain.TaskCompleted, ""
	if err != nil {
		status, msg = domain.TaskFailed, err.Error()
	}
	fin := context.WithoutCancel(ctx)
	if ok, ferr := r.leases.Finish(fin, task.ID, instance, status, msg); ferr != nil {
		return ferr
	} else if !ok {
		r.log.Warn("评测任务收口失败：租约已丢失或状态已变", "task", task.ID)
	}
	return nil
}

func (r *Runner) heartbeat(ctx context.Context, cancel context.CancelFunc, lost *atomic.Bool, taskID int64, instance string) {
	t := time.NewTicker(r.HeartbeatEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			status, ok, err := r.leases.Heartbeat(ctx, taskID, instance)
			switch {
			case err != nil:
				r.log.Warn("评测心跳失败", "task", taskID, "err", err)
			case !ok || status != domain.TaskRunning:
				lost.Store(true)
				cancel()
				return
			default:
				if _, err := r.leases.SyncProgress(ctx, taskID); err != nil {
					r.log.Warn("评测进度同步失败", "task", taskID, "err", err)
				}
			}
		}
	}
}

func (r *Runner) execute(ctx context.Context, task domain.EvalTask) error {
	cands, err := r.tasks.Candidates(ctx, task.ID)
	if err != nil {
		return err
	}
	items, err := r.datasets.ListAllItems(ctx, task.DatasetID, r.limits.MaxItems)
	if err != nil {
		return err
	}
	done, err := r.results.DoneUnits(ctx, task.ID)
	if err != nil {
		return err
	}

	// 基线复用：条目带来源日志、基线是已有版本时，批量取日志摘要
	reuse := map[int64]port.LogReuse{}
	for _, c := range cands {
		if c.Kind != domain.CandidateBaseline || c.SceneVersionID == nil {
			continue
		}
		var ids []int64
		for _, it := range items {
			if it.SourceLogID != nil && !done[[2]int64{c.ID, it.ID}] {
				ids = append(ids, *it.SourceLogID)
			}
		}
		if len(ids) > 0 {
			infos, err := r.logs.ReuseInfo(ctx, task.WorkspaceID, ids)
			if err != nil {
				r.log.Warn("读取基线复用日志失败，改为重跑", "task", task.ID, "err", err)
			}
			for _, in := range infos {
				reuse[in.ID] = in
			}
		}
	}

	comp := r.composite(task.Config)
	conc := task.Config.Concurrency
	if conc <= 0 {
		conc = 1
	}
	conc = min(conc, r.limits.MaxConcurrency)

	var (
		wg        sync.WaitGroup
		sem       = make(chan struct{}, conc)
		mu        sync.Mutex
		authFails = map[int64]int{}
		succeeded = map[int64]bool{}
		fatal     error
	)
	runCtx, stop := context.WithCancel(ctx)
	defer stop()

dispatch:
	for _, c := range cands {
		for _, it := range items {
			if done[[2]int64{c.ID, it.ID}] {
				continue
			}
			select {
			case <-runCtx.Done():
				break dispatch
			case sem <- struct{}{}:
			}
			wg.Add(1)
			go func(u unit) {
				defer wg.Done()
				defer func() { <-sem }()
				res, authFail := r.process(runCtx, task, u, reuse, comp)
				if res == nil {
					return // 被中断，不落结果
				}
				if _, err := r.results.Insert(runCtx, res); err != nil && runCtx.Err() == nil {
					r.log.Error("评测结果写入失败", "task", task.ID, "err", err)
				}
				mu.Lock()
				defer mu.Unlock()
				if res.Status == domain.ResultSuccess {
					succeeded[u.cand.ID] = true
				} else if authFail {
					authFails[u.cand.ID]++
					if authFails[u.cand.ID] >= authFailLimit && !succeeded[u.cand.ID] && fatal == nil {
						fatal = &fatalError{fmt.Sprintf("「%s」连续鉴权失败，供应商凭证可能已失效，任务已终止", u.cand.Name)}
						stop()
					}
				}
			}(unit{cand: c, item: it})
		}
	}
	wg.Wait()
	if fatal != nil {
		return fatal
	}
	return ctx.Err()
}

func (r *Runner) composite(cfg domain.TaskConfig) Composite {
	c := Composite{RuleWeight: cfg.RuleWeight}
	if len(cfg.Rules) > 0 {
		c.Rule = &RuleScorer{Rules: cfg.Rules}
	}
	if cfg.Judge != nil {
		c.Judge = &LLMJudgeScorer{Invoker: r.inv, Spec: *cfg.Judge}
		c.JudgeW = cfg.Judge.Weight
	}
	return c
}

// process 回放并评分一个单元。返回 nil 表示被中断（不落结果）；authFail 表示失败原因为上游鉴权失败。
func (r *Runner) process(ctx context.Context, task domain.EvalTask, u unit, reuse map[int64]port.LogReuse, comp Composite) (res *domain.EvalResult, authFail bool) {
	res = &domain.EvalResult{
		TaskID: task.ID, CandidateID: u.cand.ID, ItemID: u.item.ID, CreatedBy: task.CreatedBy, Status: domain.ResultSuccess,
	}
	cfg := u.cand.Config

	reused := false
	if u.cand.Kind == domain.CandidateBaseline && u.cand.SceneVersionID != nil && u.item.SourceLogID != nil {
		if in, ok := reuse[*u.item.SourceLogID]; ok && in.VersionID == *u.cand.SceneVersionID && in.Status == domain.CallSuccess {
			id := in.ID
			res.Output, res.PromptTokens, res.CompletionTokens = in.Content, int32(in.PromptTokens), int32(in.CompletionTokens)
			res.LatencyMS, res.ReusedLogID = in.LatencyMS, &id
			reused = true
		}
	}
	if !reused {
		msgs := domain.RenderLenient(cfg.Messages, cfg.Variables, u.item.Input)
		out, err := r.inv.Chat(ctx, ChatRequest{
			ModelID: cfg.ModelID, FallbackModelID: cfg.FallbackModelID, Params: cfg.Params, Messages: msgs,
			Timeout: time.Duration(cfg.TimeoutMS) * time.Millisecond, Retries: int(cfg.RetryTimes),
		})
		if err != nil {
			if ctx.Err() != nil {
				return nil, false
			}
			res.Status, res.ErrorMsg = domain.ResultFailed, truncate(err.Error(), 500)
			var ue *port.UpstreamError
			authFail = errors.As(err, &ue) && (ue.Status == 401 || ue.Status == 403)
			return res, authFail
		}
		res.Output, res.PromptTokens, res.CompletionTokens = out.Content, int32(out.PromptTokens), int32(out.CompletionTokens)
		res.LatencyMS = out.LatencyMS
	}

	if comp.Enabled() {
		so := comp.Score(ctx, ScoreInput{Input: u.item.Input, Output: res.Output, Expected: u.item.ExpectedOutput})
		if ctx.Err() != nil {
			return nil, false
		}
		res.Score, res.AutoScore, res.Detail, res.FormatOK = so.Score, so.Score, so.Detail, so.FormatOK
		res.JudgePromptTok, res.JudgeCompleteTok = int32(so.PromptTokens), int32(so.CompletionTokens)
	}
	return res, false
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
