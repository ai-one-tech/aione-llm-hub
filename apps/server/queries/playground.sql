-- name: ListPlaygroundSessions :many
SELECT * FROM playground_session
WHERE workspace_id = $1 AND created_by = $2 AND deleted_at IS NULL
ORDER BY updated_at DESC, id DESC
LIMIT $3 OFFSET $4;

-- name: CountPlaygroundSessions :one
SELECT count(*) FROM playground_session
WHERE workspace_id = $1 AND created_by = $2 AND deleted_at IS NULL;

-- name: GetPlaygroundSession :one
SELECT * FROM playground_session
WHERE workspace_id = $1 AND created_by = $2 AND id = $3 AND deleted_at IS NULL;

-- name: CreatePlaygroundSession :one
INSERT INTO playground_session (workspace_id, created_by, title, api_key_id, scene_code, input_mode, options)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: RenamePlaygroundSession :one
UPDATE playground_session SET title = $4, updated_at = now()
WHERE workspace_id = $1 AND created_by = $2 AND id = $3 AND deleted_at IS NULL
RETURNING *;

-- name: TouchPlaygroundSession :one
UPDATE playground_session
SET api_key_id = $4, scene_code = $5, input_mode = $6, options = $7, updated_at = now()
WHERE workspace_id = $1 AND created_by = $2 AND id = $3 AND deleted_at IS NULL
RETURNING *;

-- name: DeletePlaygroundSession :execrows
UPDATE playground_session SET deleted_at = now(), updated_at = now()
WHERE workspace_id = $1 AND created_by = $2 AND id = $3 AND deleted_at IS NULL;

-- name: ListPlaygroundMessages :many
SELECT * FROM playground_message WHERE workspace_id = $1 AND session_id = $2 ORDER BY id;

-- name: AddPlaygroundMessage :one
INSERT INTO playground_message (session_id, workspace_id, role, content, status, error_msg, trace_id, biz_id,
    latency_ms, first_token_ms, prompt_tokens, completion_tokens, debug, raw_response)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;
