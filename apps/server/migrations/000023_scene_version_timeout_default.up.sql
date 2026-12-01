-- 新建版本的默认超时由 1 分钟调整为 10 分钟（仅影响新插入且未显式指定的行）
ALTER TABLE scene_version ALTER COLUMN timeout_ms SET DEFAULT 600000;
