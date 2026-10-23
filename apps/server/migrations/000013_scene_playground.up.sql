-- 调用来源：区分真实业务调用（api）与管理端「场景测试」调用（playground）。
-- 分区表父表增列会级联到所有分区；常量默认值为元数据变更，不重写数据。
ALTER TABLE call_log ADD COLUMN source TEXT NOT NULL DEFAULT 'api' CHECK (source IN ('api', 'playground'));

-- 场景测试会话：按操作人（created_by）私有，工作空间隔离走 RLS。
-- api_key_id 不设外键：Key 可被删除，历史会话需保留；明文 Key 绝不入库。
CREATE TABLE playground_session (
    id           BIGSERIAL PRIMARY KEY,
    workspace_id BIGINT      NOT NULL REFERENCES workspace (id),
    created_by   TEXT        NOT NULL,
    title        TEXT        NOT NULL DEFAULT '',
    api_key_id   BIGINT      NOT NULL DEFAULT 0,
    scene_code   TEXT        NOT NULL DEFAULT '',
    input_mode   TEXT        NOT NULL DEFAULT 'form' CHECK (input_mode IN ('form', 'json', 'text')),
    options      JSONB       NOT NULL DEFAULT '{}',   -- {stream, debug}
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ
);
CREATE INDEX idx_playground_session_owner ON playground_session (workspace_id, created_by, updated_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE playground_message (
    id                BIGSERIAL PRIMARY KEY,
    session_id        BIGINT      NOT NULL REFERENCES playground_session (id) ON DELETE CASCADE,
    workspace_id      BIGINT      NOT NULL REFERENCES workspace (id),
    role              TEXT        NOT NULL CHECK (role IN ('user', 'assistant')),
    content           TEXT        NOT NULL DEFAULT '',
    status            TEXT        NOT NULL DEFAULT 'success' CHECK (status IN ('success', 'failed', 'interrupted')),
    error_msg         TEXT        NOT NULL DEFAULT '',
    trace_id          TEXT        NOT NULL DEFAULT '',
    biz_id            TEXT        NOT NULL DEFAULT '',
    latency_ms        BIGINT      NOT NULL DEFAULT 0,
    first_token_ms    BIGINT      NOT NULL DEFAULT 0,
    prompt_tokens     INT         NOT NULL DEFAULT 0,
    completion_tokens INT         NOT NULL DEFAULT 0,
    debug             JSONB,                          -- debug=true 时网关回显的上游请求
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_playground_message_session ON playground_message (session_id, id);

ALTER TABLE playground_session ENABLE ROW LEVEL SECURITY;
ALTER TABLE playground_session FORCE ROW LEVEL SECURITY;
CREATE POLICY ws_isolation ON playground_session
    USING (workspace_id = app_current_workspace() OR app_rls_bypass())
    WITH CHECK (workspace_id = app_current_workspace() OR app_rls_bypass());

ALTER TABLE playground_message ENABLE ROW LEVEL SECURITY;
ALTER TABLE playground_message FORCE ROW LEVEL SECURITY;
CREATE POLICY ws_isolation ON playground_message
    USING (workspace_id = app_current_workspace() OR app_rls_bypass())
    WITH CHECK (workspace_id = app_current_workspace() OR app_rls_bypass());
