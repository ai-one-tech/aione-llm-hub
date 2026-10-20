-- name: ListModels :many
SELECT * FROM model
WHERE deleted_at IS NULL AND (sqlc.narg('provider_id')::bigint IS NULL OR provider_id = sqlc.narg('provider_id'))
ORDER BY id;

-- name: GetModel :one
SELECT * FROM model WHERE id = $1 AND deleted_at IS NULL;

-- name: CreateModel :one
INSERT INTO model (provider_id, name, model_id, context_length, capabilities, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateModel :one
UPDATE model SET name = $2, context_length = $3, capabilities = $4, updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SetModelStatus :execrows
UPDATE model SET status = $2, updated_at = now() WHERE id = $1 AND deleted_at IS NULL;

-- name: DeleteModel :execrows
UPDATE model SET deleted_at = now(), updated_at = now() WHERE id = $1 AND deleted_at IS NULL;
