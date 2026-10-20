-- name: ListProviders :many
SELECT * FROM provider WHERE deleted_at IS NULL ORDER BY id;

-- name: GetProvider :one
SELECT * FROM provider WHERE id = $1 AND deleted_at IS NULL;

-- name: CreateProvider :one
INSERT INTO provider (name, type, base_url, credential, created_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateProvider :one
UPDATE provider
SET name = $2, base_url = $3,
    credential = CASE WHEN $4::text = '' THEN credential ELSE $4::text END,
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SetProviderStatus :execrows
UPDATE provider SET status = $2, updated_at = now() WHERE id = $1 AND deleted_at IS NULL;

-- name: DeleteProvider :execrows
UPDATE provider SET deleted_at = now(), updated_at = now() WHERE id = $1 AND deleted_at IS NULL;

-- name: CountModelsOfProvider :one
SELECT count(*) FROM model WHERE provider_id = $1 AND deleted_at IS NULL;
