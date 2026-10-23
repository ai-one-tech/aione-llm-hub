-- 管理端用户与工作空间的多对多关系（平台级，无 RLS）。
-- 超级管理员（is_super）不依赖此表，天然拥有全部工作空间与全部权限。
ALTER TABLE admin_user ADD COLUMN is_super BOOLEAN NOT NULL DEFAULT false;
-- 存量数据：最早创建的用户即初始管理员，升为超级管理员，保证升级后仍有人可管理
UPDATE admin_user SET is_super = true
WHERE id = (SELECT min(id) FROM admin_user WHERE deleted_at IS NULL);

CREATE TABLE workspace_member (
    workspace_id BIGINT      NOT NULL REFERENCES workspace (id),
    user_id      BIGINT      NOT NULL REFERENCES admin_user (id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, user_id)
);
CREATE INDEX idx_workspace_member_user ON workspace_member (user_id);
