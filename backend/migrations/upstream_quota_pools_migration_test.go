package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration194DefinesSharedQuotaPoolContract(t *testing.T) {
	content, err := FS.ReadFile("194_upstream_quota_pools.sql")
	require.NoError(t, err)
	sql := string(content)

	require.Contains(t, sql, "CREATE TABLE IF NOT EXISTS upstream_quota_pools")
	require.Contains(t, sql, "ALTER TABLE accounts ADD COLUMN IF NOT EXISTS quota_pool_id BIGINT NULL")
	require.Contains(t, sql, "FOREIGN KEY (quota_pool_id) REFERENCES upstream_quota_pools(id) ON DELETE SET NULL")
	require.Contains(t, sql, "CHECK (credential_source IN ('account', 'standalone'))")
	require.Contains(t, sql, "CHECK (quota_source IN ('manual', 'auto', 'hybrid'))")
	require.Equal(t, 1, strings.Count(sql, "quota_pool_id BIGINT NULL"))
}

func TestMigration195SimplifiesSharedQuotaPoolContract(t *testing.T) {
	content, err := FS.ReadFile("195_simplify_upstream_quota_pools.sql")
	require.NoError(t, err)
	sql := string(content)

	require.Contains(t, sql, "SET quota_source = 'auto', total_limit = 0")
	require.Contains(t, sql, "CHECK (quota_source IN ('manual', 'auto'))")
	for _, column := range []string{
		"daily_limit",
		"weekly_limit",
		"daily_used",
		"weekly_used",
		"daily_reset_at",
		"weekly_reset_at",
		"last_usage_reset_at",
	} {
		require.Contains(t, sql, "DROP COLUMN IF EXISTS "+column)
	}
}
