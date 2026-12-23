package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/infra/db/sqlc"
	"aione-llm-hub/server/internal/usecase/port"
)

type callLogRepository struct{ pool *pgxpool.Pool }

func NewCallLogRepository(pool *pgxpool.Pool) port.CallLogRepository {
	return &callLogRepository{pool: pool}
}

const insertCallLogSQL = `INSERT INTO call_log (workspace_id, trace_id, api_key_id, entry_type, biz_id, scene_id, scene_code,
 scene_version_id, version_no, model_id, input, output, prompt_tokens, completion_tokens, status, error_msg,
 fallback_used, usage_estimated, stream, latency_ms, created_at, source,
 cached_tokens, cache_write_tokens, cost, price_input, price_output, price_cache_hit, price_cache_write, client_ip)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30)`

const upsertUsageSQL = `INSERT INTO usage_daily_stat (stat_date, workspace_id, scene_id, version_id, model_id, api_key_id, client_ip,
 call_count, fail_count, prompt_tokens, completion_tokens, total_tokens, cost)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
 ON CONFLICT (stat_date, workspace_id, scene_id, version_id, model_id, api_key_id, client_ip) DO UPDATE SET
   call_count = usage_daily_stat.call_count + EXCLUDED.call_count,
   fail_count = usage_daily_stat.fail_count + EXCLUDED.fail_count,
   prompt_tokens = usage_daily_stat.prompt_tokens + EXCLUDED.prompt_tokens,
   completion_tokens = usage_daily_stat.completion_tokens + EXCLUDED.completion_tokens,
   total_tokens = usage_daily_stat.total_tokens + EXCLUDED.total_tokens,
   cost = usage_daily_stat.cost + EXCLUDED.cost,
   updated_at = now()`

type usageKey struct {
	date                         string
	ws, scene, version, model, k int64
	ip                           string
}

type usageVal struct {
	calls, fails, prompt, completion int64
	cost                             float64
}

// WriteBatch 使用 pgx.Batch 一次往返写入；COPY 在启用 RLS 的表上不可用，故用批量 INSERT。
// 同批用量先在内存按维度合并，再 upsert，减少写放大。
func (r *callLogRepository) WriteBatch(ctx context.Context, events []*domain.CallEvent) error {
	if len(events) == 0 {
		return nil
	}
	agg := map[usageKey]*usageVal{}
	logs := &pgx.Batch{}
	for _, e := range events {
		input, _ := json.Marshal(map[string]any{"variables": e.InputVars, "images": e.ImageRefs, "renderedMessages": e.RenderedMessages, "clientRequest": e.ClientRequest, "rawRequest": e.RawRequest, "rawRequestPath": e.RawRequestPath, "rawRequestHeaders": e.RawRequestHeaders, "apiPath": e.APIPath})
		output, _ := json.Marshal(map[string]any{"content": e.Response, "rawResponse": e.RawResponse, "rawResponseStatus": e.RawResponseStatus, "rawResponseHeaders": e.RawResponseHeaders})
		logs.Queue(insertCallLogSQL, e.WorkspaceID, e.TraceID, e.ApiKeyID, e.EntryType, e.BizID, e.SceneID, e.SceneCode,
			e.SceneVersionID, e.VersionNo, e.ModelID, input, output, e.PromptTokens, e.CompletionTokens, e.Status, e.ErrorMsg,
			e.FallbackUsed, e.UsageEstimated, e.Stream, e.LatencyMS, e.CreatedAt, sourceOrAPI(e.Source),
			e.CachedTokens, e.CacheWriteTokens, e.Cost, e.Price.Input, e.Price.Output, e.Price.CacheHit, e.Price.CacheWrite, e.ClientIP)

		k := usageKey{e.CreatedAt.In(time.Local).Format("2006-01-02"), e.WorkspaceID, e.SceneID, e.SceneVersionID, e.ModelID, e.ApiKeyID, e.ClientIP}
		v := agg[k]
		if v == nil {
			v = &usageVal{}
			agg[k] = v
		}
		v.calls++
		if e.Status != domain.CallSuccess {
			v.fails++
		}
		v.prompt += int64(e.PromptTokens)
		v.completion += int64(e.CompletionTokens)
		v.cost += e.Cost
	}
	usage := &pgx.Batch{}
	for k, v := range agg {
		usage.Queue(upsertUsageSQL, k.date, k.ws, k.scene, k.version, k.model, k.k, k.ip, v.calls, v.fails, v.prompt, v.completion, v.prompt+v.completion, roundCost(v.cost))
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.rls_bypass', 'on', true)"); err != nil {
		return err
	}
	for _, b := range []*pgx.Batch{logs, usage} {
		br := tx.SendBatch(ctx, b)
		for i := 0; i < b.Len(); i++ {
			if _, err := br.Exec(); err != nil {
				_ = br.Close()
				return mapPartitionErr(err)
			}
		}
		if err := br.Close(); err != nil {
			return mapPartitionErr(err)
		}
	}
	return tx.Commit(ctx)
}

// roundCost 内存累加后舍入到 6 位，避免浮点尾差写入 NUMERIC(20,6)。
func roundCost(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func sourceOrAPI(s string) string {
	if s == "" {
		return domain.SourceAPI
	}
	return s
}

func mapPartitionErr(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23514" { // no partition of relation found for row
		return fmt.Errorf("%w: %v", port.ErrNoPartition, err)
	}
	return err
}

func narg[T any](ok bool, mk func() T) T {
	var zero T
	if !ok {
		return zero
	}
	return mk()
}

func textArg(s string) pgtype.Text {
	return narg(s != "", func() pgtype.Text { return pgtype.Text{String: s, Valid: true} })
}
func int8Arg(p *int64) pgtype.Int8 {
	return narg(p != nil, func() pgtype.Int8 { return pgtype.Int8{Int64: *p, Valid: true} })
}

func (r *callLogRepository) Search(ctx context.Context, f port.CallLogFilter) ([]domain.CallLogItem, int64, error) {
	var items []domain.CallLogItem
	var total int64
	err := withWorkspace(ctx, r.pool, f.WorkspaceID, func(q *sqlc.Queries) error {
		cnt, err := q.CountCallLogs(ctx, sqlc.CountCallLogsParams{
			WorkspaceID: f.WorkspaceID, FromTs: f.From, ToTs: f.To, SceneCode: textArg(f.SceneCode), VersionID: int8Arg(f.VersionID),
			ModelID: int8Arg(f.ModelID), Status: textArg(f.Status), EntryType: textArg(f.EntryType), Source: textArg(f.Source), TraceID: textArg(f.TraceID), BizID: textArg(f.BizID), ApiKeyID: int8Arg(f.ApiKeyID), ClientIp: textArg(f.ClientIP),
		})
		if err != nil {
			return err
		}
		total = cnt
		rows, err := q.SearchCallLogs(ctx, sqlc.SearchCallLogsParams{
			WorkspaceID: f.WorkspaceID, FromTs: f.From, ToTs: f.To, SceneCode: textArg(f.SceneCode), VersionID: int8Arg(f.VersionID),
			ModelID: int8Arg(f.ModelID), Status: textArg(f.Status), EntryType: textArg(f.EntryType), Source: textArg(f.Source), TraceID: textArg(f.TraceID), BizID: textArg(f.BizID), ApiKeyID: int8Arg(f.ApiKeyID), ClientIp: textArg(f.ClientIP),
			Lim: int32(f.PageSize), Off: int32((f.Page - 1) * f.PageSize),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			items = append(items, domain.CallLogItem{
				ID: row.ID, TraceID: row.TraceID, CreatedAt: row.CreatedAt, EntryType: row.EntryType, BizID: row.BizID, Source: row.Source,
				SceneID: row.SceneID, SceneCode: row.SceneCode, SceneVersionID: row.SceneVersionID, VersionNo: row.VersionNo,
				ModelID: row.ModelID, Status: row.Status, PromptTokens: row.PromptTokens, CompletionTokens: row.CompletionTokens,
				LatencyMS: row.LatencyMs, FallbackUsed: row.FallbackUsed, UsageEstimated: row.UsageEstimated, Stream: row.Stream,
				ApiKeyID: row.ApiKeyID, ApiKeyName: row.ApiKeyName, ApiKeyValue: row.ApiKey, Cost: row.Cost, ClientIP: row.ClientIp,
			})
		}
		return nil
	})
	return items, total, mapErr(err)
}

func (r *callLogRepository) Get(ctx context.Context, workspaceID, id int64) (*domain.CallLogDetail, error) {
	var out domain.CallLogDetail
	err := withWorkspace(ctx, r.pool, workspaceID, func(q *sqlc.Queries) error {
		row, err := q.GetCallLog(ctx, sqlc.GetCallLogParams{WorkspaceID: workspaceID, ID: id})
		if err != nil {
			return err
		}
		out = domain.CallLogDetail{
			CallLogItem: domain.CallLogItem{
				ID: row.ID, TraceID: row.TraceID, CreatedAt: row.CreatedAt, EntryType: row.EntryType, BizID: row.BizID, Source: row.Source,
				SceneID: row.SceneID, SceneCode: row.SceneCode, SceneVersionID: row.SceneVersionID, VersionNo: row.VersionNo,
				ModelID: row.ModelID, Status: row.Status, PromptTokens: row.PromptTokens, CompletionTokens: row.CompletionTokens,
				LatencyMS: row.LatencyMs, FallbackUsed: row.FallbackUsed, UsageEstimated: row.UsageEstimated, Stream: row.Stream,
				Cost: row.Cost, ClientIP: row.ClientIp,
			},
			ErrorMsg: row.ErrorMsg, CachedTokens: row.CachedTokens, CacheWriteTokens: row.CacheWriteTokens,
			Price: domain.ResolvedPrice{Input: row.PriceInput, Output: row.PriceOutput, CacheHit: row.PriceCacheHit, CacheWrite: row.PriceCacheWrite},
		}
		out.ApiKeyID = row.ApiKeyID
		if kb, kerr := q.GetApiKeyBrief(ctx, sqlc.GetApiKeyBriefParams{WorkspaceID: workspaceID, ID: row.ApiKeyID}); kerr == nil {
			out.ApiKeyName, out.ApiKeyValue = kb.Name, kb.Key
		}
		if ls, lerr := q.SceneLabels(ctx, sqlc.SceneLabelsParams{WorkspaceID: workspaceID, Column2: []int64{row.SceneID}}); lerr == nil && len(ls) > 0 {
			out.SceneName = ls[0].Name
		}
		var in struct {
			Variables        map[string]any         `json:"variables"`
			Images           []domain.ImageRef      `json:"images"`
			RenderedMessages []domain.PromptMessage `json:"renderedMessages"`
			ClientRequest    string                 `json:"clientRequest"`
			RawRequest       string                 `json:"rawRequest"`
			RawRequestPath   string                 `json:"rawRequestPath"`
			RawRequestHdrs   map[string]string      `json:"rawRequestHeaders"`
			APIPath          string                 `json:"apiPath"`
		}
		_ = json.Unmarshal(row.Input, &in)
		out.InputVars, out.RenderedMessages, out.RawRequest = in.Variables, in.RenderedMessages, in.RawRequest
		out.Images = in.Images
		out.ClientRequest = in.ClientRequest
		out.RawRequestPath, out.RawRequestHeaders = in.RawRequestPath, in.RawRequestHdrs
		out.APIPath = in.APIPath
		var o struct {
			Content     string            `json:"content"`
			RawResponse string            `json:"rawResponse"`
			Status      int               `json:"rawResponseStatus"`
			Headers     map[string]string `json:"rawResponseHeaders"`
		}
		_ = json.Unmarshal(row.Output, &o)
		out.Response, out.RawResponse = o.Content, o.RawResponse
		out.RawResponseStatus, out.RawResponseHeaders = o.Status, o.Headers
		return nil
	})
	if err != nil {
		return nil, mapErr(err)
	}
	return &out, nil
}

// ---- 分区维护 ----

type partitionManager struct{ pool *pgxpool.Pool }

func NewPartitionManager(pool *pgxpool.Pool) port.PartitionManager {
	return &partitionManager{pool: pool}
}

var partNameRe = regexp.MustCompile(`^call_log_(\d{8})$`)

func utcDay(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func (m *partitionManager) EnsureRange(ctx context.Context, from, to time.Time) error {
	for d := utcDay(from); !d.After(utcDay(to)); d = d.AddDate(0, 0, 1) {
		next := d.AddDate(0, 0, 1)
		// 名称与边界均由程序生成，不含外部输入
		sql := fmt.Sprintf("CREATE TABLE IF NOT EXISTS call_log_%s PARTITION OF call_log FOR VALUES FROM ('%s') TO ('%s')",
			d.Format("20060102"), d.Format("2006-01-02 15:04:05+00"), next.Format("2006-01-02 15:04:05+00"))
		if _, err := m.pool.Exec(ctx, sql); err != nil {
			return fmt.Errorf("创建分区 %s 失败: %w", d.Format("20060102"), err)
		}
	}
	return nil
}

func (m *partitionManager) DropExpired(ctx context.Context, now time.Time, retentionDays int) ([]string, error) {
	rows, err := m.pool.Query(ctx, `SELECT c.relname FROM pg_inherits i
		JOIN pg_class c ON c.oid = i.inhrelid JOIN pg_class p ON p.oid = i.inhparent WHERE p.relname = 'call_log'`)
	if err != nil {
		return nil, err
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		names = append(names, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	cutoff := now.AddDate(0, 0, -retentionDays)
	var dropped []string
	for _, n := range names {
		g := partNameRe.FindStringSubmatch(n)
		if g == nil {
			continue
		}
		day, err := time.Parse("20060102", g[1])
		if err != nil {
			continue
		}
		if !day.AddDate(0, 0, 1).After(cutoff) { // 分区结束时间不晚于保留期起点：整区过期
			if _, err := m.pool.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s", n)); err != nil {
				return dropped, fmt.Errorf("删除分区 %s 失败: %w", n, err)
			}
			dropped = append(dropped, n)
		}
	}
	return dropped, nil
}

// ---- 用量查询 ----

type usageRepository struct{ pool *pgxpool.Pool }

func NewUsageRepository(pool *pgxpool.Pool) port.UsageRepository { return &usageRepository{pool: pool} }

func dateArg(t time.Time) pgtype.Date {
	t = t.In(time.Local)
	return pgtype.Date{Time: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
}

func (r *usageRepository) Trend(ctx context.Context, ws int64, from, to time.Time, sceneID *int64) ([]domain.UsagePoint, error) {
	var out []domain.UsagePoint
	err := withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.UsageTrend(ctx, sqlc.UsageTrendParams{WorkspaceID: ws, FromDate: dateArg(from), ToDate: dateArg(to), SceneID: int8Arg(sceneID)})
		for _, row := range rows {
			out = append(out, domain.UsagePoint{
				Date: row.StatDate.Time.Format("2006-01-02"), CallCount: row.CallCount, FailCount: row.FailCount,
				PromptTokens: row.PromptTokens, CompletionTokens: row.CompletionTokens, TotalTokens: row.TotalTokens, Cost: row.Cost,
			})
		}
		return err
	})
	return out, mapErr(err)
}

func (r *usageRepository) Rank(ctx context.Context, ws int64, dim string, from, to time.Time, limit int, sort string) ([]domain.UsageRankItem, error) {
	var out []domain.UsageRankItem
	err := withWorkspace(ctx, r.pool, ws, func(q *sqlc.Queries) error {
		rows, err := q.UsageRank(ctx, sqlc.UsageRankParams{Dim: dim, WorkspaceID: ws, FromDate: dateArg(from), ToDate: dateArg(to), Lim: int32(limit), Sort: sort})
		if err != nil {
			return err
		}
		ids := make([]int64, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.KeyID)
			out = append(out, domain.UsageRankItem{
				KeyID: row.KeyID, KeyText: row.KeyText, CallCount: row.CallCount, FailCount: row.FailCount,
				PromptTokens: row.PromptTokens, CompletionTokens: row.CompletionTokens, TotalTokens: row.TotalTokens, Cost: row.Cost,
			})
		}
		labels := map[int64]string{}
		descs := map[int64]string{}
		switch dim {
		case "scene":
			ls, err := q.SceneLabels(ctx, sqlc.SceneLabelsParams{WorkspaceID: ws, Column2: ids})
			for _, l := range ls {
				labels[l.ID] = l.Name
				descs[l.ID] = l.SceneCode
			}
			if err != nil {
				return err
			}
		case "version":
			ls, err := q.VersionLabels(ctx, sqlc.VersionLabelsParams{WorkspaceID: ws, Column2: ids})
			for _, l := range ls {
				labels[l.ID] = fmt.Sprintf("%s v%d", l.SceneName, l.VersionNo)
				descs[l.ID] = l.SceneCode
				if l.Remark != "" {
					descs[l.ID] += " · " + l.Remark
				}
			}
			if err != nil {
				return err
			}
		case "model":
			ls, err := q.ModelLabels(ctx, ids)
			for _, l := range ls {
				labels[l.ID] = l.Name
				descs[l.ID] = l.ProviderName
			}
			if err != nil {
				return err
			}
		case "clientIp":
			// 来源 IP 本身即标签；历史数据未记录 IP，归入「未知」
		default:
			ls, err := q.ApiKeyLabels(ctx, sqlc.ApiKeyLabelsParams{WorkspaceID: ws, Column2: ids})
			for _, l := range ls {
				labels[l.ID] = l.Name
			}
			if err != nil {
				return err
			}
		}
		for i := range out {
			if dim == "clientIp" {
				out[i].Label = out[i].KeyText
				if out[i].Label == "" {
					out[i].Label = "未知"
				}
				continue
			}
			out[i].Label = labels[out[i].KeyID]
			out[i].Desc = descs[out[i].KeyID]
			if out[i].Label == "" {
				out[i].Label = fmt.Sprintf("#%d", out[i].KeyID)
			}
		}
		return nil
	})
	return out, mapErr(err)
}
