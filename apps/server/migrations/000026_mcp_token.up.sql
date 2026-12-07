-- MCP 管理令牌：绑定工作空间与创建者用户，仅存 SHA-256 哈希；前缀用于展示
CREATE TABLE mcp_token (
    id            BIGSERIAL PRIMARY KEY,
    workspace_id  BIGINT      NOT NULL REFERENCES workspace (id),
    user_id       BIGINT      NOT NULL REFERENCES admin_user (id),
    name          TEXT        NOT NULL,
    token_hash    TEXT        NOT NULL,
    token_prefix  TEXT        NOT NULL,
    status        TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    expire_at     TIMESTAMPTZ,
    last_used_at  TIMESTAMPTZ,
    created_by    TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_mcp_token_hash ON mcp_token (token_hash);
CREATE INDEX idx_mcp_token_workspace ON mcp_token (workspace_id);

ALTER TABLE mcp_token ENABLE ROW LEVEL SECURITY;
ALTER TABLE mcp_token FORCE ROW LEVEL SECURITY;
CREATE POLICY ws_isolation ON mcp_token
    USING (workspace_id = app_current_workspace() OR app_rls_bypass())
    WITH CHECK (workspace_id = app_current_workspace() OR app_rls_bypass());
