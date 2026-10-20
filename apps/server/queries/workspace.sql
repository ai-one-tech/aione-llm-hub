-- name: ListWorkspaces :many
SELECT id, code, name, created_by, created_at, updated_at
FROM workspace
WHERE deleted_at IS NULL
ORDER BY id;
