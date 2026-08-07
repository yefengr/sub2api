CREATE TABLE IF NOT EXISTS upstream_quota_pools (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    platform VARCHAR(50) NOT NULL,
    credential_source VARCHAR(20) NOT NULL DEFAULT 'account',
    source_account_id BIGINT NULL REFERENCES accounts(id) ON DELETE SET NULL,
    probe_base_url VARCHAR(500) NULL,
    probe_api_key_encrypted TEXT NULL,
    quota_source VARCHAR(20) NOT NULL DEFAULT 'manual',
    total_limit NUMERIC(20,8) NOT NULL DEFAULT 0,
    daily_limit NUMERIC(20,8) NOT NULL DEFAULT 0,
    weekly_limit NUMERIC(20,8) NOT NULL DEFAULT 0,
    total_used NUMERIC(20,8) NOT NULL DEFAULT 0,
    daily_used NUMERIC(20,8) NOT NULL DEFAULT 0,
    weekly_used NUMERIC(20,8) NOT NULL DEFAULT 0,
    remaining_quota NUMERIC(20,8) NOT NULL DEFAULT 0,
    last_probe_at TIMESTAMPTZ NULL,
    fresh_until TIMESTAMPTZ NULL,
    probe_status VARCHAR(20) NOT NULL DEFAULT 'unknown',
    last_error TEXT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    daily_reset_at TIMESTAMPTZ NULL,
    weekly_reset_at TIMESTAMPTZ NULL,
    last_usage_reset_at TIMESTAMPTZ NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT upstream_quota_pools_credential_source_check CHECK (credential_source IN ('account', 'standalone')),
    CONSTRAINT upstream_quota_pools_quota_source_check CHECK (quota_source IN ('manual', 'auto', 'hybrid')),
    CONSTRAINT upstream_quota_pools_limits_non_negative CHECK (total_limit >= 0 AND daily_limit >= 0 AND weekly_limit >= 0)
);

ALTER TABLE accounts ADD COLUMN IF NOT EXISTS quota_pool_id BIGINT NULL;
ALTER TABLE accounts DROP CONSTRAINT IF EXISTS accounts_quota_pool_id_fkey;
ALTER TABLE accounts ADD CONSTRAINT accounts_quota_pool_id_fkey
    FOREIGN KEY (quota_pool_id) REFERENCES upstream_quota_pools(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_upstream_quota_pools_platform ON upstream_quota_pools(platform);
CREATE INDEX IF NOT EXISTS idx_upstream_quota_pools_enabled ON upstream_quota_pools(enabled);
CREATE INDEX IF NOT EXISTS idx_accounts_quota_pool_id ON accounts(quota_pool_id);
