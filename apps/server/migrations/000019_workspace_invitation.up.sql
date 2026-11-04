-- 工作空间成员角色与邮箱邀请（平台级，无 RLS）。
-- 角色：admin 可管理本空间成员与邀请，member 仅使用业务功能；存量成员一律为 member。
ALTER TABLE workspace_member ADD COLUMN role TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('admin', 'member'));

-- 邀请只存 token 的 SHA-256；一次性使用，过期按 expires_at 动态判定（不落库）。
-- 同一空间同一邮箱最多一条 pending（重复邀请即重发）。
CREATE TABLE workspace_invitation (
    id               BIGSERIAL PRIMARY KEY,
    workspace_id     BIGINT      NOT NULL REFERENCES workspace (id),
    email            TEXT        NOT NULL,
    role             TEXT        NOT NULL CHECK (role IN ('admin', 'member')),
    token_hash       TEXT        NOT NULL,
    status           TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'revoked')),
    invited_by       TEXT        NOT NULL DEFAULT '',
    expires_at       TIMESTAMPTZ NOT NULL,
    last_sent_at     TIMESTAMPTZ,
    last_send_error  TEXT        NOT NULL DEFAULT '',
    accepted_user_id BIGINT REFERENCES admin_user (id),
    accepted_at      TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_workspace_invitation_token ON workspace_invitation (token_hash);
CREATE UNIQUE INDEX uk_workspace_invitation_pending ON workspace_invitation (workspace_id, email) WHERE status = 'pending';
CREATE INDEX idx_workspace_invitation_workspace ON workspace_invitation (workspace_id, status);
