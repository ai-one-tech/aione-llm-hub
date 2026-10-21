-- name: ListApiKeys :many
SELECT * FROM api_key WHERE workspace_id = $1 AND deleted_at IS NULL ORDER BY id DESC;

-- name: GetApiKey :one
SELECT * FROM api_key WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: CreateApiKey :one
INSERT INTO api_key (workspace_id, name, key, expire_at, scene_whitelist, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateApiKey :one
UPDATE api_key SET name = $3, expire_at = $4, scene_whitelist = $5, updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: SetApiKeyStatus :execrows
UPDATE api_key SET status = $3, updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: DeleteApiKey :execrows
UPDATE api_key SET deleted_at = now(), updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: FindApiKeyByValue :one
-- 网关鉴权：按 Key 值反查（需 RLS 绕过，仅 repository 内部使用）
SELECT * FROM api_key WHERE key = $1 AND deleted_at IS NULL;

-- name: TouchApiKeys :exec
-- 批量更新最近使用时间（需 RLS 绕过）
UPDATE api_key SET last_used_at = $2 WHERE id = ANY($1::bigint[]);
