-- 生效切换事件：版本本身不可变，"谁在何时把生效版本从 vX 切到 vY"单独追加记录（只增不改）
CREATE TABLE scene_activation (
    id              BIGSERIAL PRIMARY KEY,
    workspace_id    BIGINT      NOT NULL REFERENCES workspace (id),
    scene_id        BIGINT      NOT NULL REFERENCES scene (id),
    from_version_id BIGINT      REFERENCES scene_version (id), -- 首次激活时为空
    to_version_id   BIGINT      NOT NULL REFERENCES scene_version (id),
    operator        TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_scene_activation_scene ON scene_activation (scene_id, id DESC);

ALTER TABLE scene_activation ENABLE ROW LEVEL SECURITY;
ALTER TABLE scene_activation FORCE ROW LEVEL SECURITY;
CREATE POLICY ws_isolation ON scene_activation
    USING (workspace_id = app_current_workspace() OR app_rls_bypass())
    WITH CHECK (workspace_id = app_current_workspace() OR app_rls_bypass());
