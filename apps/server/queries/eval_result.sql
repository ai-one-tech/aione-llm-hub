-- name: InsertEvalResult :execrows
INSERT INTO eval_run_result (workspace_id, task_id, candidate_id, item_id, output, score, auto_score, score_detail,
                             prompt_tokens, completion_tokens, judge_prompt_tokens, judge_completion_tokens,
                             latency_ms, status, error_msg, format_ok, reused_log_id, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
ON CONFLICT (task_id, candidate_id, item_id) DO NOTHING;

-- name: ListEvalDoneUnits :many
SELECT candidate_id, item_id FROM eval_run_result WHERE workspace_id = $1 AND task_id = $2;

-- name: GetEvalResult :one
SELECT * FROM eval_run_result WHERE workspace_id = $1 AND task_id = $2 AND id = $3;

-- name: SetEvalManualScore :one
-- manual 为空表示撤销人工分，有效分回落到自动分
UPDATE eval_run_result
SET manual_score = sqlc.narg('manual')::numeric,
    manual_by = CASE WHEN sqlc.narg('manual')::numeric IS NULL THEN NULL ELSE @by::text END,
    manual_at = CASE WHEN sqlc.narg('manual')::numeric IS NULL THEN NULL ELSE now() END,
    manual_note = @note::text,
    score = COALESCE(sqlc.narg('manual')::numeric, auto_score),
    updated_at = now()
WHERE workspace_id = @workspace_id AND task_id = @task_id AND id = @id
RETURNING *;

-- name: AggregateEvalResults :many
SELECT candidate_id,
       count(*)::bigint AS total,
       (count(*) FILTER (WHERE status = 'success'))::bigint AS success,
       (count(*) FILTER (WHERE status <> 'success'))::bigint AS failed,
       COALESCE(avg(score) FILTER (WHERE status = 'success'), 0)::float8 AS avg_score,
       (count(score) FILTER (WHERE status = 'success'))::bigint AS scored,
       (count(*) FILTER (WHERE status = 'success' AND score >= @pass_score::numeric))::bigint AS passed,
       count(format_ok)::bigint AS format_known,
       (count(*) FILTER (WHERE format_ok))::bigint AS format_ok_cnt,
       COALESCE(avg(latency_ms) FILTER (WHERE status = 'success'), 0)::float8 AS avg_latency,
       COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms) FILTER (WHERE status = 'success'), 0)::float8 AS p95_latency,
       COALESCE(sum(prompt_tokens), 0)::bigint AS prompt_tokens,
       COALESCE(sum(completion_tokens), 0)::bigint AS completion_tokens,
       COALESCE(sum(judge_prompt_tokens + judge_completion_tokens), 0)::bigint AS judge_tokens
FROM eval_run_result
WHERE workspace_id = @workspace_id AND task_id = @task_id
GROUP BY candidate_id;

-- name: ListEvalCompareItems :many
SELECT i.id AS item_id, count(*) OVER ()::bigint AS total
FROM eval_dataset_item i
WHERE i.workspace_id = @workspace_id
  AND i.id IN (SELECT r0.item_id FROM eval_run_result r0 WHERE r0.task_id = @task_id)
  AND (
    @filter::text = ''
    OR (@filter::text = 'failed' AND EXISTS (
        SELECT 1 FROM eval_run_result r WHERE r.task_id = @task_id AND r.item_id = i.id AND r.status <> 'success'))
    OR (@filter::text = 'reviewed' AND EXISTS (
        SELECT 1 FROM eval_run_result r WHERE r.task_id = @task_id AND r.item_id = i.id AND r.manual_score IS NOT NULL))
    OR (@filter::text = 'worse_than_baseline' AND EXISTS (
        SELECT 1
        FROM eval_run_result r
        JOIN eval_candidate c ON c.id = r.candidate_id AND c.kind = 'candidate'
        JOIN eval_run_result b ON b.task_id = r.task_id AND b.item_id = r.item_id
        JOIN eval_candidate bc ON bc.id = b.candidate_id AND bc.kind = 'baseline'
        WHERE r.task_id = @task_id AND r.item_id = i.id AND r.score IS NOT NULL AND b.score IS NOT NULL AND r.score < b.score))
  )
ORDER BY i.id
LIMIT @lim OFFSET @off;

-- name: ListEvalResultsByItems :many
SELECT * FROM eval_run_result WHERE workspace_id = $1 AND task_id = $2 AND item_id = ANY(@item_ids::bigint[]) ORDER BY item_id, candidate_id;
