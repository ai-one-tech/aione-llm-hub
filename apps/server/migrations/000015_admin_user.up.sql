-- 管理端用户：平台级（无工作空间归属，不启用 RLS）。
-- 密码仅存 bcrypt 哈希；用户名在未删除用户中唯一（软删除后可复用）。
CREATE TABLE admin_user (
    id            BIGSERIAL PRIMARY KEY,
    username      TEXT        NOT NULL,
    display_name  TEXT        NOT NULL DEFAULT '',
    password_hash TEXT        NOT NULL,
    status        TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    last_login_at TIMESTAMPTZ,
    created_by    TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at    TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_admin_user_username ON admin_user (username) WHERE deleted_at IS NULL;
