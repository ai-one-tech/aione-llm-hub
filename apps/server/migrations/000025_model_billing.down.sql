ALTER TABLE usage_daily_stat DROP COLUMN IF EXISTS cost;
ALTER TABLE call_log
    DROP COLUMN IF EXISTS price_cache_write, DROP COLUMN IF EXISTS price_cache_hit,
    DROP COLUMN IF EXISTS price_output, DROP COLUMN IF EXISTS price_input,
    DROP COLUMN IF EXISTS cost, DROP COLUMN IF EXISTS cache_write_tokens, DROP COLUMN IF EXISTS cached_tokens;
ALTER TABLE model
    DROP COLUMN IF EXISTS price_cache_write, DROP COLUMN IF EXISTS price_cache_hit,
    DROP COLUMN IF EXISTS price_output, DROP COLUMN IF EXISTS price_input;
