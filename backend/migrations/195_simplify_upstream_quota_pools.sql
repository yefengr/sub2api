UPDATE upstream_quota_pools
SET quota_source = 'auto', total_limit = 0
WHERE quota_source = 'hybrid';

ALTER TABLE upstream_quota_pools
    DROP CONSTRAINT IF EXISTS upstream_quota_pools_quota_source_check;
ALTER TABLE upstream_quota_pools
    DROP CONSTRAINT IF EXISTS upstream_quota_pools_limits_non_negative;

ALTER TABLE upstream_quota_pools
    ADD CONSTRAINT upstream_quota_pools_quota_source_check
    CHECK (quota_source IN ('manual', 'auto'));
ALTER TABLE upstream_quota_pools
    ADD CONSTRAINT upstream_quota_pools_total_limit_non_negative
    CHECK (total_limit >= 0);

ALTER TABLE upstream_quota_pools
    DROP COLUMN IF EXISTS daily_limit,
    DROP COLUMN IF EXISTS weekly_limit,
    DROP COLUMN IF EXISTS daily_used,
    DROP COLUMN IF EXISTS weekly_used,
    DROP COLUMN IF EXISTS daily_reset_at,
    DROP COLUMN IF EXISTS weekly_reset_at,
    DROP COLUMN IF EXISTS last_usage_reset_at;
