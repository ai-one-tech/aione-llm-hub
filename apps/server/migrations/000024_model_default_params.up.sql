-- 模型级默认调用参数：场景版本同名参数优先，未配置的参数回落到这里
ALTER TABLE model ADD COLUMN default_params JSONB NOT NULL DEFAULT '{}';
