-- 回滚：去掉空间维度（各空间副本会同时存在，名称冲突时需人工处理）。
DROP POLICY IF EXISTS ws_isolation ON provider;
DROP POLICY IF EXISTS ws_isolation ON model;
ALTER TABLE provider DISABLE ROW LEVEL SECURITY;
ALTER TABLE model DISABLE ROW LEVEL SECURITY;
DROP INDEX IF EXISTS uk_provider_name;
DROP INDEX IF EXISTS uk_model_provider_model;
DROP INDEX IF EXISTS idx_provider_workspace;
DROP INDEX IF EXISTS idx_model_workspace;
ALTER TABLE provider DROP COLUMN workspace_id;
ALTER TABLE model DROP COLUMN workspace_id;
CREATE UNIQUE INDEX uk_provider_name ON provider (name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX uk_model_provider_model ON model (provider_id, model_id) WHERE deleted_at IS NULL;
