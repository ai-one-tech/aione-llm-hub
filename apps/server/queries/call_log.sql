-- name: SearchCallLogs :many
SELECT id, trace_id, created_at, entry_type, biz_id, scene_id, scene_code, scene_version_id, version_no,
       model_id, status, prompt_tokens, completion_tokens, latency_ms, fallback_used, usage_estimated, stream
FROM call_log
WHERE workspace_id = @workspace_id
  AND created_at >= @from_ts::timestamptz AND created_at < @to_ts::timestamptz
  AND (sqlc.narg('scene_code')::text IS NULL OR scene_code = sqlc.narg('scene_code')::text)
  AND (sqlc.narg('version_id')::bigint IS NULL OR scene_version_id = sqlc.narg('version_id')::bigint)
  AND (sqlc.narg('model_id')::bigint IS NULL OR model_id = sqlc.narg('model_id')::bigint)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('entry_type')::text IS NULL OR entry_type = sqlc.narg('entry_type')::text)
  AND (sqlc.narg('trace_id')::text IS NULL OR trace_id = sqlc.narg('trace_id')::text)
  AND (sqlc.narg('biz_id')::text IS NULL OR biz_id = sqlc.narg('biz_id')::text)
ORDER BY created_at DESC, id DESC
LIMIT @lim OFFSET @off;

-- name: CountCallLogs :one
SELECT count(*) FROM call_log
WHERE workspace_id = @workspace_id
  AND created_at >= @from_ts::timestamptz AND created_at < @to_ts::timestamptz
  AND (sqlc.narg('scene_code')::text IS NULL OR scene_code = sqlc.narg('scene_code')::text)
  AND (sqlc.narg('version_id')::bigint IS NULL OR scene_version_id = sqlc.narg('version_id')::bigint)
  AND (sqlc.narg('model_id')::bigint IS NULL OR model_id = sqlc.narg('model_id')::bigint)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('entry_type')::text IS NULL OR entry_type = sqlc.narg('entry_type')::text)
  AND (sqlc.narg('trace_id')::text IS NULL OR trace_id = sqlc.narg('trace_id')::text)
  AND (sqlc.narg('biz_id')::text IS NULL OR biz_id = sqlc.narg('biz_id')::text);

-- name: GetCallLog :one
SELECT * FROM call_log WHERE workspace_id = $1 AND id = $2 ORDER BY created_at DESC LIMIT 1;
