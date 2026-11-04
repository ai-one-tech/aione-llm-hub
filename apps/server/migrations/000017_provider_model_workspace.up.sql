-- 供应商与模型改为工作空间级资源：加 workspace_id 并启用 RLS。
-- 存量数据：最早的工作空间沿用原记录，其余每个工作空间各复制一份，
-- 并把本空间内 scene_version / call_log / usage_daily_stat / 评测配置对旧模型的引用重映射到副本。
-- 迁移需要跨空间读写，临时开启 RLS 绕过（会话级，结束时复位）。
SELECT set_config('app.rls_bypass', 'on', false);

ALTER TABLE provider ADD COLUMN workspace_id BIGINT REFERENCES workspace (id);
ALTER TABLE model ADD COLUMN workspace_id BIGINT REFERENCES workspace (id);

DO $$
DECLARE
    first_ws BIGINT;
    ws       BIGINT;
    p        RECORD;
    m        RECORD;
    new_pid  BIGINT;
    new_mid  BIGINT;
BEGIN
    SELECT min(id) INTO first_ws FROM workspace WHERE deleted_at IS NULL;
    IF first_ws IS NULL THEN
        -- 没有任何工作空间则不可能有场景引用，旧的平台级数据直接清除
        DELETE FROM model;
        DELETE FROM provider;
    ELSE
        UPDATE provider SET workspace_id = first_ws;
        UPDATE model SET workspace_id = first_ws;

        FOR ws IN SELECT id FROM workspace WHERE deleted_at IS NULL AND id <> first_ws ORDER BY id LOOP
            FOR p IN SELECT * FROM provider WHERE workspace_id = first_ws ORDER BY id LOOP
                INSERT INTO provider (workspace_id, name, type, base_url, credential, status, created_by, created_at, updated_at, deleted_at)
                VALUES (ws, p.name, p.type, p.base_url, p.credential, p.status, p.created_by, p.created_at, p.updated_at, p.deleted_at)
                RETURNING id INTO new_pid;

                FOR m IN SELECT * FROM model WHERE provider_id = p.id ORDER BY id LOOP
                    INSERT INTO model (workspace_id, provider_id, name, model_id, task_type, context_length, capabilities, status, created_by, created_at, updated_at, deleted_at)
                    VALUES (ws, new_pid, m.name, m.model_id, m.task_type, m.context_length, m.capabilities, m.status, m.created_by, m.created_at, m.updated_at, m.deleted_at)
                    RETURNING id INTO new_mid;

                    UPDATE scene_version SET model_id = new_mid WHERE workspace_id = ws AND model_id = m.id;
                    UPDATE scene_version SET fallback_model_id = new_mid WHERE workspace_id = ws AND fallback_model_id = m.id;
                    UPDATE call_log SET model_id = new_mid WHERE workspace_id = ws AND model_id = m.id;
                    UPDATE usage_daily_stat SET model_id = new_mid WHERE workspace_id = ws AND model_id = m.id;
                    UPDATE eval_candidate
                       SET config = jsonb_set(config, '{model_id}', to_jsonb(new_mid))
                     WHERE workspace_id = ws AND (config->>'model_id') = m.id::text;
                    UPDATE eval_candidate
                       SET config = jsonb_set(config, '{fallback_model_id}', to_jsonb(new_mid))
                     WHERE workspace_id = ws AND (config->>'fallback_model_id') = m.id::text;
                    UPDATE eval_task
                       SET config = jsonb_set(config, '{judge,model_id}', to_jsonb(new_mid))
                     WHERE workspace_id = ws AND (config->'judge'->>'model_id') = m.id::text;
                END LOOP;
            END LOOP;
        END LOOP;
    END IF;
END $$;

ALTER TABLE provider ALTER COLUMN workspace_id SET NOT NULL;
ALTER TABLE model ALTER COLUMN workspace_id SET NOT NULL;

DROP INDEX uk_provider_name;
CREATE UNIQUE INDEX uk_provider_name ON provider (workspace_id, name) WHERE deleted_at IS NULL;
DROP INDEX uk_model_provider_model;
CREATE UNIQUE INDEX uk_model_provider_model ON model (workspace_id, provider_id, model_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_provider_workspace ON provider (workspace_id);
CREATE INDEX idx_model_workspace ON model (workspace_id);

DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['provider', 'model'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY ws_isolation ON %I USING (workspace_id = app_current_workspace() OR app_rls_bypass()) WITH CHECK (workspace_id = app_current_workspace() OR app_rls_bypass())', t);
    END LOOP;
END $$;

SELECT set_config('app.rls_bypass', '', false);
