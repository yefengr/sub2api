package repository

import (
	"context"
	"database/sql"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestQuotaPoolDeleteRejectsBoundAccounts(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &quotaPoolRepository{db: db}

	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM upstream_quota_pools")).
		WithArgs(int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT EXISTS (SELECT 1 FROM upstream_quota_pools WHERE id = $1)")).
		WithArgs(int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	err = repo.Delete(context.Background(), 3)

	require.ErrorIs(t, err, service.ErrQuotaPoolInUse)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPoolTotalRemainingUsesConfiguredSource(t *testing.T) {
	now := time.Now().UTC()

	require.Equal(t, 20.0, poolTotalRemaining(&service.QuotaPool{
		Enabled: true, QuotaSource: service.QuotaPoolSourceManual,
		TotalLimit: 100, TotalUsed: 80, RemainingQuota: 40,
	}, now))
	require.Equal(t, 40.0, poolTotalRemaining(&service.QuotaPool{
		Enabled: true, QuotaSource: service.QuotaPoolSourceAuto,
		TotalLimit: 100, TotalUsed: 80, RemainingQuota: 40,
	}, now))
	require.Equal(t, 0.0, poolTotalRemaining(&service.QuotaPool{
		Enabled: false, TotalLimit: 100, TotalUsed: 10,
	}, now))
}

func TestCountCoveredUnboundAccountsCountsAccountLevelTotalQuota(t *testing.T) {
	count := countCoveredUnboundAccounts([]map[string]any{
		{"quota_limit": 10.0, "quota_used": 4.0},
		{"quota_limit": 0.0},
		{},
	})

	require.Equal(t, 1, count)
}

func TestQuotaPoolIncrementUsageReturnsSharedState(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &quotaPoolRepository{db: db}

	mock.ExpectQuery("UPDATE upstream_quota_pools").
		WithArgs(2.5, int64(4)).
		WillReturnRows(sqlmock.NewRows([]string{
			"total_used", "total_limit", "remaining_quota",
		}).AddRow(12.5, 100.0, 87.5))

	state, err := repo.IncrementUsage(context.Background(), 4, 2.5)

	require.NoError(t, err)
	require.Equal(t, 12.5, state.TotalUsed)
	require.Equal(t, 87.5, state.RemainingQuota)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestQuotaPoolIncrementUsageRejectsExhaustedPool(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := &quotaPoolRepository{db: db}

	mock.ExpectQuery("UPDATE upstream_quota_pools").
		WithArgs(1.0, int64(5)).
		WillReturnError(sql.ErrNoRows)

	_, err = repo.IncrementUsage(context.Background(), 5, 1)

	require.ErrorIs(t, err, service.ErrQuotaPoolExceeded)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUsageBillingRoutesAccountCostToSharedPool(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	mock.ExpectBegin()
	tx, err := db.Begin()
	require.NoError(t, err)
	mock.ExpectQuery("UPDATE upstream_quota_pools").
		WithArgs(3.0, int64(11)).
		WillReturnRows(sqlmock.NewRows([]string{
			"total_used", "total_limit", "remaining_quota",
		}).AddRow(3.0, 100.0, 97.0))
	mock.ExpectCommit()

	result := &service.UsageBillingApplyResult{}
	err = (&usageBillingRepository{}).applyUsageBillingEffects(context.Background(), tx, &service.UsageBillingCommand{
		AccountID:          22,
		AccountQuotaPoolID: ptrInt64(11),
		AccountQuotaCost:   3,
		AccountType:        service.AccountTypeAPIKey,
	}, result)
	require.NoError(t, err)
	require.NotNil(t, result.PoolQuotaState)
	require.Nil(t, result.QuotaState)
	require.NoError(t, tx.Commit())
	require.NoError(t, mock.ExpectationsWereMet())
}

func ptrInt64(value int64) *int64 {
	return &value
}
