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

-- name: CountModelsOfProvider :one
SELECT count(*) FROM model WHERE workspace_id = $1 AND provider_id = $2 AND deleted_at IS NULL;
