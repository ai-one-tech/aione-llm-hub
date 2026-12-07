-- name: ListModels :many
SELECT * FROM model
WHERE workspace_id = @workspace_id AND deleted_at IS NULL
  AND (sqlc.narg('provider_id')::bigint IS NULL OR provider_id = sqlc.narg('provider_id'))
ORDER BY id;

-- name: GetModel :one
SELECT * FROM model WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: CreateModel :one
INSERT INTO model (workspace_id, provider_id, name, model_id, context_length, capabilities, default_params, created_by,
                   price_input, price_output, price_cache_hit, price_cache_write)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: UpdateModel :one
UPDATE model SET name = $3, context_length = $4, capabilities = $5, default_params = $6,
    price_input = $7, price_output = $8, price_cache_hit = $9, price_cache_write = $10, updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: SetModelStatus :execrows
UPDATE model SET status = $3, updated_at = now() WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: DeleteModel :execrows
UPDATE model SET deleted_at = now(), updated_at = now() WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: SetModelsStatus :execrows
UPDATE model SET status = @status, updated_at = now()
WHERE workspace_id = @workspace_id AND id = ANY(@ids::bigint[]) AND deleted_at IS NULL;

-- name: ListActiveSceneUsageByModels :many
SELECT sv.model_id, sv.fallback_model_id, s.id AS scene_id, s.task_type, sv.id AS version_id, s.scene_code, s.name AS scene_name, sv.version_no
FROM scene s
JOIN scene_version sv ON sv.id = s.active_version_id
WHERE s.workspace_id = @workspace_id AND s.deleted_at IS NULL AND sv.status = 'active'
  AND (sv.model_id = ANY(@ids::bigint[]) OR sv.fallback_model_id = ANY(@ids::bigint[]))
ORDER BY s.scene_code;
