-- 行级安全基座。
-- 约定：应用在事务内通过 set_config('app.workspace_id', <id>, true) 设置当前工作空间；
-- 少数必须跨空间的内部操作（API Key 按值反查、模型引用检查、日志批量写入）在事务内设置
-- app.rls_bypass='on'，仅 repository 内部的 withBypass 可用，不暴露给用例层。
--
-- 工作空间级业务表按下方模板启用 RLS：
--
--   ALTER TABLE <t> ENABLE ROW LEVEL SECURITY;
--   ALTER TABLE <t> FORCE ROW LEVEL SECURITY;   -- 表所有者同样受约束（超级用户始终绕过，应用不得使用超级用户连接）
--   CREATE POLICY ws_isolation ON <t>
--       USING (workspace_id = app_current_workspace() OR app_rls_bypass())
--       WITH CHECK (workspace_id = app_current_workspace() OR app_rls_bypass());
--
-- 未设置上下文时 app_current_workspace() 返回 NULL，谓词不成立，查询无结果。
CREATE OR REPLACE FUNCTION app_current_workspace() RETURNS BIGINT
LANGUAGE sql STABLE AS
$$ SELECT NULLIF(current_setting('app.workspace_id', true), '')::BIGINT $$;

CREATE OR REPLACE FUNCTION app_rls_bypass() RETURNS BOOLEAN
LANGUAGE sql STABLE AS
$$ SELECT COALESCE(current_setting('app.rls_bypass', true), '') = 'on' $$;
