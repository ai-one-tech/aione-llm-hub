-- name: InsertAuditLog :exec
INSERT INTO audit_log (operator, operator_id, workspace_id, source, ip, action, target_type, target_id, target_name, success, summary, detail)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: ListAuditLogs :many
SELECT * FROM audit_log
WHERE (sqlc.narg('operator')::text IS NULL OR operator = sqlc.narg('operator'))
  AND (sqlc.narg('action')::text IS NULL OR action = sqlc.narg('action') OR action LIKE sqlc.narg('action') || '.%')
  AND (sqlc.narg('target_type')::text IS NULL OR target_type = sqlc.narg('target_type'))
  AND (sqlc.narg('source')::text IS NULL OR source = sqlc.narg('source'))
  AND (sqlc.narg('success')::boolean IS NULL OR success = sqlc.narg('success'))
  AND (sqlc.narg('from_at')::timestamptz IS NULL OR created_at >= sqlc.narg('from_at'))
  AND (sqlc.narg('to_at')::timestamptz IS NULL OR created_at <= sqlc.narg('to_at'))
  AND (sqlc.narg('keyword')::text IS NULL OR summary ILIKE '%' || sqlc.narg('keyword') || '%' OR target_name ILIKE '%' || sqlc.narg('keyword') || '%')
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('lim') OFFSET sqlc.arg('off');

-- name: CountAuditLogs :one
SELECT count(*) FROM audit_log
WHERE (sqlc.narg('operator')::text IS NULL OR operator = sqlc.narg('operator'))
  AND (sqlc.narg('action')::text IS NULL OR action = sqlc.narg('action') OR action LIKE sqlc.narg('action') || '.%')
  AND (sqlc.narg('target_type')::text IS NULL OR target_type = sqlc.narg('target_type'))
  AND (sqlc.narg('source')::text IS NULL OR source = sqlc.narg('source'))
  AND (sqlc.narg('success')::boolean IS NULL OR success = sqlc.narg('success'))
  AND (sqlc.narg('from_at')::timestamptz IS NULL OR created_at >= sqlc.narg('from_at'))
  AND (sqlc.narg('to_at')::timestamptz IS NULL OR created_at <= sqlc.narg('to_at'))
  AND (sqlc.narg('keyword')::text IS NULL OR summary ILIKE '%' || sqlc.narg('keyword') || '%' OR target_name ILIKE '%' || sqlc.narg('keyword') || '%');

-- name: GetAuditLog :one
SELECT * FROM audit_log WHERE id = $1;

-- name: PurgeAuditLogs :execrows
DELETE FROM audit_log WHERE created_at < $1;
