-- name: ListMcpTokens :many
SELECT * FROM mcp_token WHERE workspace_id = $1 ORDER BY id DESC;

-- name: GetMcpToken :one
SELECT * FROM mcp_token WHERE workspace_id = $1 AND id = $2;

-- name: CreateMcpToken :one
INSERT INTO mcp_token (workspace_id, user_id, name, token_hash, token_prefix, expire_at, created_by, token_enc)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: SetMcpTokenStatus :execrows
UPDATE mcp_token SET status = $3, updated_at = now() WHERE workspace_id = $1 AND id = $2;

-- name: DeleteMcpToken :execrows
DELETE FROM mcp_token WHERE workspace_id = $1 AND id = $2;

-- name: FindMcpTokenByHash :one
-- MCP 鉴权：按哈希反查（需 RLS 绕过，仅 repository 内部使用）
SELECT * FROM mcp_token WHERE token_hash = $1;

-- name: TouchMcpToken :exec
-- 更新最近使用时间（需 RLS 绕过）
UPDATE mcp_token SET last_used_at = $2 WHERE id = $1;
