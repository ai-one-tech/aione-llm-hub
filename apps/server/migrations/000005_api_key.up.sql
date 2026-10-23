CREATE TABLE api_key (
    id              BIGSERIAL PRIMARY KEY,
    workspace_id    BIGINT      NOT NULL REFERENCES workspace (id),
    name            TEXT        NOT NULL,
    key             TEXT        NOT NULL,                  -- gw_ 前缀；一期明文存储，列表脱敏
    status          TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    expire_at       TIMESTAMPTZ,
    scene_whitelist JSONB       NOT NULL DEFAULT '[]',     -- sceneCode 数组，空表示不限制
    last_used_at    TIMESTAMPTZ,
    created_by      TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_api_key_key ON api_key (key) WHERE deleted_at IS NULL;
CREATE INDEX idx_api_key_workspace ON api_key (workspace_id);

ALTER TABLE api_key ENABLE ROW LEVEL SECURITY;
ALTER TABLE api_key FORCE ROW LEVEL SECURITY;
CREATE POLICY ws_isolation ON api_key
    USING (workspace_id = app_current_workspace() OR app_rls_bypass())
    WITH CHECK (workspace_id = app_current_workspace() OR app_rls_bypass());
