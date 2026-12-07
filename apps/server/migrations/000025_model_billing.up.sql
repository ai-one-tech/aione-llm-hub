-- 计费：模型单价（元 / 百万 token）。缓存两项可空，NULL 表示与输入价相同
ALTER TABLE model
    ADD COLUMN price_input       NUMERIC(12, 4) NOT NULL DEFAULT 0,
    ADD COLUMN price_output      NUMERIC(12, 4) NOT NULL DEFAULT 0,
    ADD COLUMN price_cache_hit   NUMERIC(12, 4),
    ADD COLUMN price_cache_write NUMERIC(12, 4);

-- 调用日志：缓存 token、费用，以及调用当时生效的单价快照（已解析缓存价回落）；对分区表为元数据级变更
ALTER TABLE call_log
    ADD COLUMN cached_tokens      INT            NOT NULL DEFAULT 0,
    ADD COLUMN cache_write_tokens INT            NOT NULL DEFAULT 0,
    ADD COLUMN cost               NUMERIC(20, 6) NOT NULL DEFAULT 0,
    ADD COLUMN price_input        NUMERIC(12, 4) NOT NULL DEFAULT 0,
    ADD COLUMN price_output       NUMERIC(12, 4) NOT NULL DEFAULT 0,
    ADD COLUMN price_cache_hit    NUMERIC(12, 4) NOT NULL DEFAULT 0,
    ADD COLUMN price_cache_write  NUMERIC(12, 4) NOT NULL DEFAULT 0;

-- 用量日聚合：费用随调用累加；统计只读本表，不扫 call_log，无需新增索引
ALTER TABLE usage_daily_stat ADD COLUMN cost NUMERIC(20, 6) NOT NULL DEFAULT 0;
