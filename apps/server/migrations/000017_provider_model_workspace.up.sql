-- 供应商与模型改为工作空间级资源：加 workspace_id 并启用 RLS。
-- 存量数据：全部归属到最早的工作空间；其余工作空间的供应商/模型由人工另行创建。
-- 迁移需要跨空间读写，临时开启 RLS 绕过（会话级，结束时复位）。
SELECT set_config('app.rls_bypass', 'on', false);

ALTER TABLE provider ADD COLUMN workspace_id BIGINT REFERENCES workspace (id);
ALTER TABLE model ADD COLUMN workspace_id BIGINT REFERENCES workspace (id);

DO $$
DECLARE
    first_ws BIGINT;
BEGIN
    SELECT min(id) INTO first_ws FROM workspace WHERE deleted_at IS NULL;
    IF first_ws IS NULL THEN
        -- 没有任何工作空间则不可能有场景引用，旧的平台级数据直接清除
        DELETE FROM model;
        DELETE FROM provider;
    ELSE
        UPDATE provider SET workspace_id = first_ws;
        UPDATE model SET workspace_id = first_ws;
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
