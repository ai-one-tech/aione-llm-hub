-- name: CreateEmailCode :exec
INSERT INTO email_verification_code (email, code_hash, expires_at) VALUES ($1, $2, $3);

-- name: GetLatestEmailCode :one
SELECT * FROM email_verification_code WHERE email = $1 ORDER BY created_at DESC, id DESC LIMIT 1;

-- name: AddEmailCodeAttempt :exec
UPDATE email_verification_code SET attempts = attempts + 1 WHERE id = $1;

-- name: ConsumeEmailCode :execrows
UPDATE email_verification_code SET consumed_at = now() WHERE id = $1 AND consumed_at IS NULL;

-- name: DeleteExpiredEmailCodes :exec
DELETE FROM email_verification_code WHERE created_at < now() - interval '1 day';
