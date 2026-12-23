-- name: SearchCallLogs :many
SELECT c.id, c.trace_id, c.created_at, c.entry_type, c.biz_id, c.scene_id, c.scene_code, c.scene_version_id, c.version_no,
       c.model_id, c.status, c.prompt_tokens, c.completion_tokens, c.latency_ms, c.fallback_used, c.usage_estimated, c.stream,
       c.source, c.cost, c.client_ip, c.api_key_id, COALESCE(k.name, '')::text AS api_key_name, COALESCE(k.key, '')::text AS api_key
FROM call_log c
LEFT JOIN api_key k ON k.id = c.api_key_id AND k.workspace_id = c.workspace_id
WHERE c.workspace_id = @workspace_id
  AND c.created_at >= @from_ts::timestamptz AND c.created_at < @to_ts::timestamptz
  AND (sqlc.narg('scene_code')::text IS NULL OR c.scene_code = sqlc.narg('scene_code')::text)
  AND (sqlc.narg('version_id')::bigint IS NULL OR c.scene_version_id = sqlc.narg('version_id')::bigint)
  AND (sqlc.narg('model_id')::bigint IS NULL OR c.model_id = sqlc.narg('model_id')::bigint)
  AND (sqlc.narg('status')::text IS NULL OR c.status = sqlc.narg('status')::text)
  AND (sqlc.narg('entry_type')::text IS NULL OR c.entry_type = sqlc.narg('entry_type')::text)
  AND (sqlc.narg('source')::text IS NULL OR c.source = sqlc.narg('source')::text)
  AND (sqlc.narg('trace_id')::text IS NULL OR c.trace_id = sqlc.narg('trace_id')::text)
  AND (sqlc.narg('biz_id')::text IS NULL OR c.biz_id = sqlc.narg('biz_id')::text)
  AND (sqlc.narg('api_key_id')::bigint IS NULL OR c.api_key_id = sqlc.narg('api_key_id')::bigint)
  AND (sqlc.narg('client_ip')::text IS NULL OR c.client_ip = sqlc.narg('client_ip')::text)
ORDER BY c.created_at DESC, c.id DESC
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
  AND (sqlc.narg('source')::text IS NULL OR source = sqlc.narg('source')::text)
  AND (sqlc.narg('trace_id')::text IS NULL OR trace_id = sqlc.narg('trace_id')::text)
  AND (sqlc.narg('biz_id')::text IS NULL OR biz_id = sqlc.narg('biz_id')::text)
  AND (sqlc.narg('api_key_id')::bigint IS NULL OR api_key_id = sqlc.narg('api_key_id')::bigint)
  AND (sqlc.narg('client_ip')::text IS NULL OR client_ip = sqlc.narg('client_ip')::text);

-- name: GetCallLog :one
SELECT * FROM call_log WHERE workspace_id = $1 AND id = $2 ORDER BY created_at DESC LIMIT 1;

-- name: GetApiKeyBrief :one
-- 日志展示用：含已删除的 Key
SELECT name, key FROM api_key WHERE workspace_id = $1 AND id = $2;

-- name: ListCallLogInputs :many
-- 评测集：按条件取调用日志的输入变量（最新优先）
SELECT id, (input -> 'variables')::jsonb AS variables
FROM call_log
WHERE workspace_id = @workspace_id AND scene_id = @scene_id AND source <> 'playground'
  AND created_at >= @from_ts::timestamptz AND created_at < @to_ts::timestamptz
  AND (sqlc.narg('version_id')::bigint IS NULL OR scene_version_id = sqlc.narg('version_id')::bigint)
  AND (sqlc.narg('model_id')::bigint IS NULL OR model_id = sqlc.narg('model_id')::bigint)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('api_key_id')::bigint IS NULL OR api_key_id = sqlc.narg('api_key_id')::bigint)
  AND (sqlc.narg('trace_id')::text IS NULL OR trace_id = sqlc.narg('trace_id')::text)
  AND (sqlc.narg('biz_id')::text IS NULL OR biz_id = sqlc.narg('biz_id')::text)
ORDER BY created_at DESC, id DESC
LIMIT @lim;

-- name: CountCallLogsForDataset :one
SELECT count(*) FROM call_log
WHERE workspace_id = @workspace_id AND scene_id = @scene_id AND source <> 'playground'
  AND created_at >= @from_ts::timestamptz AND created_at < @to_ts::timestamptz
  AND (sqlc.narg('version_id')::bigint IS NULL OR scene_version_id = sqlc.narg('version_id')::bigint)
  AND (sqlc.narg('model_id')::bigint IS NULL OR model_id = sqlc.narg('model_id')::bigint)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('api_key_id')::bigint IS NULL OR api_key_id = sqlc.narg('api_key_id')::bigint)
  AND (sqlc.narg('trace_id')::text IS NULL OR trace_id = sqlc.narg('trace_id')::text)
  AND (sqlc.narg('biz_id')::text IS NULL OR biz_id = sqlc.narg('biz_id')::text);

-- name: GetCallLogInputsByIDs :many
SELECT id, (input -> 'variables')::jsonb AS variables, scene_id, source
FROM call_log
WHERE workspace_id = $1 AND id = ANY(@ids::bigint[]);

-- name: GetCallLogsForReuse :many
-- 基线复用：取状态、版本、响应与 token
SELECT id, scene_version_id, status, (output ->> 'content')::text AS content, prompt_tokens, completion_tokens, latency_ms
FROM call_log
WHERE workspace_id = $1 AND id = ANY(@ids::bigint[]);
