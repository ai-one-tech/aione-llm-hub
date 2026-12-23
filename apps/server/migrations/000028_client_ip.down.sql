-- 回退前先把不同来源 IP 的聚合行合并，否则无法恢复原主键（表启用 RLS，需旁路才能读写全部行）
SELECT set_config('app.rls_bypass', 'on', true);
CREATE TEMP TABLE _usage_merge ON COMMIT DROP AS
SELECT stat_date, workspace_id, scene_id, version_id, model_id, api_key_id, unit_type,
       sum(call_count) AS call_count, sum(fail_count) AS fail_count, sum(prompt_tokens) AS prompt_tokens,
       sum(completion_tokens) AS completion_tokens, sum(total_tokens) AS total_tokens, sum(cost) AS cost, max(updated_at) AS updated_at
FROM usage_daily_stat
GROUP BY stat_date, workspace_id, scene_id, version_id, model_id, api_key_id, unit_type;
DELETE FROM usage_daily_stat;
ALTER TABLE usage_daily_stat DROP CONSTRAINT usage_daily_stat_pkey;
ALTER TABLE usage_daily_stat DROP COLUMN client_ip;
INSERT INTO usage_daily_stat (stat_date, workspace_id, scene_id, version_id, model_id, api_key_id, unit_type,
       call_count, fail_count, prompt_tokens, completion_tokens, total_tokens, cost, updated_at)
SELECT * FROM _usage_merge;
ALTER TABLE usage_daily_stat ADD PRIMARY KEY (stat_date, workspace_id, scene_id, version_id, model_id, api_key_id);

ALTER TABLE call_log DROP COLUMN IF EXISTS client_ip;
