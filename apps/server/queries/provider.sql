-- name: ListProviders :many
SELECT * FROM provider WHERE workspace_id = $1 AND deleted_at IS NULL ORDER BY id;

-- name: GetProvider :one
SELECT * FROM provider WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: CreateProvider :one
INSERT INTO provider (workspace_id, name, type, base_url, credential, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateProvider :one
UPDATE provider
SET name = $3, base_url = $4,
    credential = CASE WHEN $5::text = '' THEN credential ELSE $5::text END,
    updated_at = now()
WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: SetProviderStatus :execrows
UPDATE provider SET status = $3, updated_at = now() WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: DeleteProvider :execrows
UPDATE provider SET deleted_at = now(), updated_at = now() WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL;

-- name: CountSceneRefsOfProvider :one
-- 供应商下的模型被多少个（未删除）场景的版本引用（主模型或备用模型）
SELECT count(DISTINCT s.id) FROM scene s
JOIN scene_version v ON v.scene_id = s.id
JOIN model m ON m.id = v.model_id OR m.id = v.fallback_model_id
WHERE s.workspace_id = $1 AND s.deleted_at IS NULL AND m.provider_id = $2;

-- name: DeleteModelsOfProvider :execrows
UPDATE model SET deleted_at = now(), updated_at = now()
WHERE workspace_id = $1 AND provider_id = $2 AND deleted_at IS NULL;
