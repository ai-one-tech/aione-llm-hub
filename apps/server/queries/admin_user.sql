-- name: ListAdminUsers :many
SELECT * FROM admin_user WHERE deleted_at IS NULL ORDER BY id;

-- name: GetAdminUser :one
SELECT * FROM admin_user WHERE id = $1 AND deleted_at IS NULL;

-- name: GetAdminUserByUsername :one
SELECT * FROM admin_user WHERE username = $1 AND deleted_at IS NULL;

-- name: CountAdminUsers :one
SELECT count(*) FROM admin_user WHERE deleted_at IS NULL;

-- name: CountActiveAdminUsers :one
SELECT count(*) FROM admin_user WHERE deleted_at IS NULL AND status = 'active';

-- name: CreateAdminUser :one
INSERT INTO admin_user (username, display_name, password_hash, created_by, is_super)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateAdminUser :one
UPDATE admin_user SET display_name = $2, updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SetAdminUserPassword :execrows
UPDATE admin_user SET password_hash = $2, updated_at = now()
WHERE id = $1 AND deleted_at IS NULL;

-- name: SetAdminUserStatus :execrows
UPDATE admin_user SET status = $2, updated_at = now()
WHERE id = $1 AND deleted_at IS NULL;

-- name: DeleteAdminUser :execrows
UPDATE admin_user SET deleted_at = now(), updated_at = now()
WHERE id = $1 AND deleted_at IS NULL;

-- name: TouchAdminUserLogin :exec
UPDATE admin_user SET last_login_at = now() WHERE id = $1;

-- name: GetAdminUserByEmail :one
SELECT * FROM admin_user WHERE email = $1 AND deleted_at IS NULL;

-- name: CreateAdminUserWithEmail :one
INSERT INTO admin_user (username, display_name, password_hash, created_by, is_super, email)
VALUES ($1, $2, $3, $4, false, $5)
RETURNING *;
