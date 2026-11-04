-- name: ListModels :many
SELECT * FROM model
WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg('provider_id')::bigint IS NULL OR provider_id = sqlc.narg('provider_id'))
ORDER BY id;

-- name: GetModel :one
SELECT * FROM model WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: CreateModel :one
INSERT INTO model (workspace_id, provider_id, name, model_id, context_length, capabilities, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateModel :one
UPDATE model SET name = $3, context_length = $4, capabilities = $5, updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: SetModelStatus :execrows
UPDATE model SET status = $3, updated_at = now() WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: DeleteModel :execrows
UPDATE model SET deleted_at = now(), updated_at = now() WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;
