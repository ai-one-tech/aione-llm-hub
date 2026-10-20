-- name: ListWorkspaces :many
SELECT *
FROM workspace
WHERE deleted_at IS NULL
ORDER BY id;

-- name: GetWorkspace :one
SELECT *
FROM workspace
WHERE id = $1 AND deleted_at IS NULL;

-- name: CreateWorkspace :one
INSERT INTO workspace (code, name, created_by)
VALUES ($1, $2, $3)
RETURNING *;

-- name: UpdateWorkspace :one
UPDATE workspace SET name = $2, updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: DeleteWorkspace :execrows
UPDATE workspace SET deleted_at = now(), updated_at = now()
WHERE id = $1 AND deleted_at IS NULL;
