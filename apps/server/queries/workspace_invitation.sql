-- name: ListWorkspaceMembers :many
SELECT m.user_id, u.username, u.display_name, u.email, u.status, u.last_login_at, m.role, m.created_at AS joined_at
FROM workspace_member m
JOIN admin_user u ON u.id = m.user_id AND u.deleted_at IS NULL
WHERE m.workspace_id = $1
ORDER BY m.created_at, m.user_id;

-- name: GetWorkspaceMemberRole :one
SELECT role FROM workspace_member WHERE workspace_id = $1 AND user_id = $2;

-- name: ListMemberRolesByUser :many
SELECT workspace_id, role FROM workspace_member WHERE user_id = $1;

-- name: SetWorkspaceMemberRole :execrows
UPDATE workspace_member SET role = $3 WHERE workspace_id = $1 AND user_id = $2;

-- name: RemoveWorkspaceMember :execrows
DELETE FROM workspace_member WHERE workspace_id = $1 AND user_id = $2;

-- name: AddWorkspaceMemberWithRole :exec
INSERT INTO workspace_member (workspace_id, user_id, role)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: CreateInvitation :one
INSERT INTO workspace_invitation (workspace_id, email, role, token_hash, invited_by, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListPendingInvitations :many
SELECT * FROM workspace_invitation
WHERE workspace_id = $1 AND status = 'pending'
ORDER BY id DESC;

-- name: GetInvitation :one
SELECT * FROM workspace_invitation WHERE id = $1 AND workspace_id = $2;

-- name: GetPendingInvitationByEmail :one
SELECT * FROM workspace_invitation
WHERE workspace_id = $1 AND email = $2 AND status = 'pending';

-- name: GetInvitationByTokenHash :one
SELECT i.*, w.name AS workspace_name
FROM workspace_invitation i
JOIN workspace w ON w.id = i.workspace_id AND w.deleted_at IS NULL
WHERE i.token_hash = $1;

-- name: RefreshInvitation :one
UPDATE workspace_invitation
SET token_hash = $2, role = $3, invited_by = $4, expires_at = $5, last_send_error = '', updated_at = now()
WHERE id = $1 AND status = 'pending'
RETURNING *;

-- name: MarkInvitationSent :exec
UPDATE workspace_invitation
SET last_sent_at = CASE WHEN sqlc.arg(send_error)::text = '' THEN now() ELSE last_sent_at END,
    last_send_error = sqlc.arg(send_error)::text,
    updated_at = now()
WHERE id = sqlc.arg(id);

-- name: RevokeInvitation :execrows
UPDATE workspace_invitation SET status = 'revoked', updated_at = now()
WHERE id = $1 AND workspace_id = $2 AND status = 'pending';

-- name: AcceptInvitation :execrows
UPDATE workspace_invitation
SET status = 'accepted', accepted_user_id = $2, accepted_at = now(), updated_at = now()
WHERE id = $1 AND status = 'pending';

-- name: SetAdminUserEmailIfEmpty :execrows
UPDATE admin_user SET email = sqlc.arg(email)::text, updated_at = now()
WHERE id = $1 AND deleted_at IS NULL AND email IS NULL;
