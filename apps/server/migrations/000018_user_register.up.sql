-- 自助注册：管理端用户增加邮箱；邮箱验证码存哈希，不存明文。
-- 邮箱统一小写保存；在未删除用户中唯一（软删除后可复用）；存量用户无邮箱（NULL）。
ALTER TABLE admin_user ADD COLUMN email TEXT;
CREATE UNIQUE INDEX uk_admin_user_email ON admin_user (email) WHERE deleted_at IS NULL AND email IS NOT NULL;

CREATE TABLE email_verification_code (
    id          BIGSERIAL PRIMARY KEY,
    email       TEXT        NOT NULL,
    code_hash   TEXT        NOT NULL,
    attempts    INT         NOT NULL DEFAULT 0,
    expires_at  TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_email_verification_code_email ON email_verification_code (email, created_at DESC);
