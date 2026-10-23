CREATE TABLE scene (
    id                BIGSERIAL PRIMARY KEY,
    workspace_id      BIGINT      NOT NULL REFERENCES workspace (id),
    scene_code        TEXT        NOT NULL,
    name              TEXT        NOT NULL,
    description       TEXT        NOT NULL DEFAULT '',
    task_type         TEXT        NOT NULL DEFAULT 'chat' CHECK (task_type IN ('chat')),
    status            TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    active_version_id BIGINT,
    activated_by      TEXT,
    activated_at      TIMESTAMPTZ,
    created_by        TEXT        NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at        TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_scene_code ON scene (workspace_id, scene_code) WHERE deleted_at IS NULL;

CREATE TABLE scene_version (
    id                BIGSERIAL PRIMARY KEY,
    workspace_id      BIGINT      NOT NULL REFERENCES workspace (id),
    scene_id          BIGINT      NOT NULL REFERENCES scene (id),
    version_no        INT         NOT NULL,
    prompt_template   JSONB       NOT NULL,                 -- [{role, content}]，content 含 {{var}}
    variable_defs     JSONB       NOT NULL DEFAULT '[]',    -- [{name, required, default, description}]
    params            JSONB       NOT NULL DEFAULT '{}',    -- temperature、max_tokens 等
    model_id          BIGINT      NOT NULL REFERENCES model (id),
    fallback_model_id BIGINT      REFERENCES model (id),
    timeout_ms        INT         NOT NULL DEFAULT 60000,   -- 非流式整体超时 / 流式相邻 chunk 空闲超时
    retry_times       INT         NOT NULL DEFAULT 0,
    status            TEXT        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    remark            TEXT        NOT NULL DEFAULT '',
    created_by        TEXT        NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (scene_id, version_no)
);
CREATE INDEX idx_scene_version_model ON scene_version (model_id);

ALTER TABLE scene ADD CONSTRAINT fk_scene_active_version
    FOREIGN KEY (active_version_id) REFERENCES scene_version (id);

-- 版本不可变：仅允许修改 status / updated_at
CREATE OR REPLACE FUNCTION scene_version_immutable() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.workspace_id <> OLD.workspace_id OR NEW.scene_id <> OLD.scene_id OR NEW.version_no <> OLD.version_no
       OR NEW.prompt_template <> OLD.prompt_template OR NEW.variable_defs <> OLD.variable_defs
       OR NEW.params <> OLD.params OR NEW.model_id <> OLD.model_id
       OR NEW.fallback_model_id IS DISTINCT FROM OLD.fallback_model_id
       OR NEW.timeout_ms <> OLD.timeout_ms OR NEW.retry_times <> OLD.retry_times THEN
        RAISE EXCEPTION 'scene_version 内容不可修改';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER trg_scene_version_immutable BEFORE UPDATE ON scene_version
    FOR EACH ROW EXECUTE FUNCTION scene_version_immutable();

ALTER TABLE scene ENABLE ROW LEVEL SECURITY;
ALTER TABLE scene FORCE ROW LEVEL SECURITY;
CREATE POLICY ws_isolation ON scene
    USING (workspace_id = app_current_workspace() OR app_rls_bypass())
    WITH CHECK (workspace_id = app_current_workspace() OR app_rls_bypass());

ALTER TABLE scene_version ENABLE ROW LEVEL SECURITY;
ALTER TABLE scene_version FORCE ROW LEVEL SECURITY;
CREATE POLICY ws_isolation ON scene_version
    USING (workspace_id = app_current_workspace() OR app_rls_bypass())
    WITH CHECK (workspace_id = app_current_workspace() OR app_rls_bypass());
