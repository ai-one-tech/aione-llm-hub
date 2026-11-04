-- name: ListMemberships :many
SELECT m.workspace_id, w.code AS workspace_code, w.name AS workspace_name,
       m.user_id, u.username, u.display_name
FROM workspace_member m
JOIN workspace w ON w.id = m.workspace_id AND w.deleted_at IS NULL
JOIN admin_user u ON u.id = m.user_id AND u.deleted_at IS NULL
ORDER BY m.workspace_id, m.user_id;

-- name: ListWorkspacesByUser :many
SELECT w.*
FROM workspace w
JOIN workspace_member m ON m.workspace_id = w.id
WHERE m.user_id = $1 AND w.deleted_at IS NULL
ORDER BY w.id;

-- name: IsWorkspaceMember :one
SELECT EXISTS (
    SELECT 1 FROM workspace_member WHERE workspace_id = $1 AND user_id = $2
);

-- 整体替换时只删除不在新名单内的成员，保留留任成员的角色
-- name: DeleteMembersByWorkspaceNotIn :exec
DELETE FROM workspace_member WHERE workspace_id = $1 AND NOT (user_id = ANY(sqlc.arg(user_ids)::bigint[]));

-- name: DeleteMembersByUserNotIn :exec
DELETE FROM workspace_member WHERE user_id = $1 AND NOT (workspace_id = ANY(sqlc.arg(workspace_ids)::bigint[]));

-- name: AddWorkspaceMembers :exec
INSERT INTO workspace_member (workspace_id, user_id)
SELECT $1, unnest(sqlc.arg(user_ids)::bigint[])
ON CONFLICT DO NOTHING;

-- name: AddUserWorkspaces :exec
INSERT INTO workspace_member (workspace_id, user_id)
SELECT unnest(sqlc.arg(workspace_ids)::bigint[]), $1
ON CONFLICT DO NOTHING;
