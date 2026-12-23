-- 来源 IP：调用日志记录请求方地址；用量日聚合增加来源 IP 维度（历史数据为空串，展示为「未知」）
ALTER TABLE call_log ADD COLUMN client_ip TEXT NOT NULL DEFAULT '';

ALTER TABLE usage_daily_stat ADD COLUMN client_ip TEXT NOT NULL DEFAULT '';
ALTER TABLE usage_daily_stat DROP CONSTRAINT usage_daily_stat_pkey;
ALTER TABLE usage_daily_stat ADD PRIMARY KEY (stat_date, workspace_id, scene_id, version_id, model_id, api_key_id, client_ip);
