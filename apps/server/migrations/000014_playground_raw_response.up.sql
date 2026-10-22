-- 场景测试：保存上游原始响应（仅开启 debug 的调用有值；由应用层限制大小）
ALTER TABLE playground_message ADD COLUMN raw_response TEXT NOT NULL DEFAULT '';
