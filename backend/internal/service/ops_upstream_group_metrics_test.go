package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type upstreamGroupAccountRepoStub struct {
	AccountRepository
	accounts []Account
	err      error
}

type upstreamGroupQuotaPoolRepoStub struct {
	QuotaPoolRepository
	summary *GroupQuotaSummary
	err     error
}

func (s *upstreamGroupQuotaPoolRepoStub) GetGroupQuotaSummary(context.Context, int64) (*GroupQuotaSummary, error) {
	return s.summary, s.err
}

func (s *upstreamGroupAccountRepoStub) ListByGroup(context.Context, int64) ([]Account, error) {
	return s.accounts, s.err
}

func TestGetUpstreamGroupMetricsAggregatesCurrentAccounts(t *testing.T) {
	groupID := int64(7)
	group := &Group{ID: groupID, RateMultiplier: 1}
	receivedAt := time.Now().Add(-time.Minute).UTC()
	freshUntil := time.Now().Add(time.Hour).UTC()
	rateOne := 1.2
	rateTwo := 1.1

	accounts := []Account{
		{
			Groups:         []*Group{group},
			RateMultiplier: &rateOne,
			Extra: map[string]any{
				UpstreamBillingProbeExtraKey: map[string]any{
					"status":          UpstreamBillingProbeStatusOK,
					"received_at":     receivedAt.Format(time.RFC3339),
					"fresh_until":     freshUntil.Format(time.RFC3339),
					"last_attempt_at": receivedAt.Format(time.RFC3339),
					"next_probe_at":   freshUntil.Format(time.RFC3339),
					"data": map[string]any{
						"effective_rate_multiplier": 1.2,
						"availability": map[string]any{
							"mode":      "wallet",
							"unit":      "USD",
							"remaining": 40.0,
						},
					},
				},
			},
		},
		{
			Groups:         []*Group{group},
			RateMultiplier: &rateTwo,
			Extra: map[string]any{
				"quota_limit": 100.0,
				"quota_used":  70.0,
			},
		},
	}
	svc := &OpsService{accountRepo: &upstreamGroupAccountRepoStub{accounts: accounts}}

	metrics, ok := svc.GetUpstreamGroupMetrics(context.Background(), groupID)

	require.True(t, ok)
	require.Equal(t, 2, metrics.AccountCount)
	require.Equal(t, 2, metrics.QuotaAccountCount)
	require.Equal(t, 2, metrics.RateAccountCount)
	require.Equal(t, 70.0, metrics.TotalRemainingQuota)
	require.Equal(t, 100.0, metrics.RateAboveRatio)
}

func TestGetUpstreamGroupMetricsKeepsLocalQuotaWhenProbeIsStale(t *testing.T) {
	groupID := int64(8)
	group := &Group{ID: groupID, RateMultiplier: 1}
	rate := 2.0
	account := Account{
		Groups:         []*Group{group},
		RateMultiplier: &rate,
		Extra: map[string]any{
			"quota_limit": 100.0,
			"quota_used":  10.0,
			UpstreamBillingProbeExtraKey: map[string]any{
				"status":          UpstreamBillingProbeStatusOK,
				"received_at":     time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
				"fresh_until":     time.Now().Add(-time.Minute).UTC().Format(time.RFC3339),
				"last_attempt_at": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
				"next_probe_at":   time.Now().Add(time.Minute).UTC().Format(time.RFC3339),
				"data": map[string]any{
					"effective_rate_multiplier": 2.0,
				},
			},
		},
	}
	svc := &OpsService{accountRepo: &upstreamGroupAccountRepoStub{accounts: []Account{account}}}

	metrics, ok := svc.GetUpstreamGroupMetrics(context.Background(), groupID)

	require.True(t, ok)
	require.Equal(t, 1, metrics.QuotaAccountCount)
	require.Zero(t, metrics.RateAccountCount)
	require.Equal(t, 90.0, metrics.TotalRemainingQuota)
	require.Zero(t, metrics.RateAboveRatio)
}

func TestGetUpstreamGroupMetricsUsesUnifiedQuotaPoolSummary(t *testing.T) {
	groupID := int64(81)
	group := &Group{ID: groupID, RateMultiplier: 1}
	rate := 1.0
	accounts := []Account{
		{Groups: []*Group{group}, RateMultiplier: &rate, Extra: map[string]any{"quota_limit": 100.0}},
		{Groups: []*Group{group}, RateMultiplier: &rate, Extra: map[string]any{"quota_limit": 100.0}},
	}
	svc := &OpsService{
		accountRepo: &upstreamGroupAccountRepoStub{accounts: accounts},
		quotaPoolRepo: &upstreamGroupQuotaPoolRepoStub{summary: &GroupQuotaSummary{
			GroupID:             groupID,
			AccountCount:        2,
			CoveredAccountCount: 2,
			TotalRemaining:      40,
		}},
	}

	metrics, ok := svc.GetUpstreamGroupMetrics(context.Background(), groupID)

	require.True(t, ok)
	require.Equal(t, 40.0, metrics.TotalRemainingQuota)
	require.Equal(t, 2, metrics.QuotaAccountCount)
}

func TestGetUpstreamGroupMetricsRejectsMissingAccountsOrGroup(t *testing.T) {
	t.Run("no accounts", func(t *testing.T) {
		svc := &OpsService{accountRepo: &upstreamGroupAccountRepoStub{}}
		metrics, ok := svc.GetUpstreamGroupMetrics(context.Background(), 9)
		require.False(t, ok)
		require.Nil(t, metrics)
	})

	t.Run("group not hydrated", func(t *testing.T) {
		svc := &OpsService{accountRepo: &upstreamGroupAccountRepoStub{accounts: []Account{{}}}}
		metrics, ok := svc.GetUpstreamGroupMetrics(context.Background(), 9)
		require.False(t, ok)
		require.Nil(t, metrics)
	})
}

func TestUpstreamAlertProbeIsFreshAcceptsRecentFailedSnapshot(t *testing.T) {
	now := time.Now().UTC()
	receivedAt := now.Add(-time.Minute)
	freshUntil := now.Add(time.Minute)

	require.True(t, upstreamAlertProbeIsFresh(&UpstreamBillingProbeSnapshot{
		Status:     UpstreamBillingProbeStatusFailed,
		ReceivedAt: &receivedAt,
		FreshUntil: &freshUntil,
	}, now))
	require.False(t, upstreamAlertProbeIsFresh(&UpstreamBillingProbeSnapshot{
		Status:     UpstreamBillingProbeStatusUnsupported,
		ReceivedAt: &receivedAt,
		FreshUntil: &freshUntil,
	}, now))
	require.False(t, upstreamAlertProbeIsFresh(&UpstreamBillingProbeSnapshot{
		Status:     UpstreamBillingProbeStatusOK,
		ReceivedAt: &receivedAt,
		FreshUntil: &receivedAt,
	}, now))
}

func TestComputeRuleMetricUpstreamGroupRequiresCompleteData(t *testing.T) {
	groupID := int64(202)
	group := &Group{ID: groupID, RateMultiplier: 1}
	rate := 1.5
	complete := Account{
		Groups:         []*Group{group},
		RateMultiplier: &rate,
		Extra: map[string]any{
			"quota_limit": 50.0,
			"quota_used":  20.0,
		},
	}
	missingQuota := Account{
		Groups:         []*Group{group},
		RateMultiplier: &rate,
	}
	staleProbe := Account{
		Groups:         []*Group{group},
		RateMultiplier: &rate,
		Extra: map[string]any{
			"quota_limit": 50.0,
			"quota_used":  10.0,
			UpstreamBillingProbeExtraKey: map[string]any{
				"status":          UpstreamBillingProbeStatusOK,
				"received_at":     time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
				"fresh_until":     time.Now().Add(-time.Minute).UTC().Format(time.RFC3339),
				"last_attempt_at": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
				"next_probe_at":   time.Now().Add(time.Minute).UTC().Format(time.RFC3339),
				"data": map[string]any{
					"effective_rate_multiplier": 1.5,
				},
			},
		},
	}

	tests := []struct {
		name       string
		metricType string
		accounts   []Account
	}{
		{
			name:       "quota missing from one account",
			metricType: OpsAlertMetricUpstreamGroupRemainingQuota,
			accounts:   []Account{complete, missingQuota},
		},
		{
			name:       "rate probe stale on one account",
			metricType: OpsAlertMetricUpstreamGroupRateAboveRatio,
			accounts:   []Account{complete, staleProbe},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opsService := &OpsService{
				accountRepo: &upstreamGroupAccountRepoStub{accounts: tt.accounts},
			}
			evaluator := &OpsAlertEvaluatorService{opsService: opsService}
			value, ok := evaluator.computeRuleMetric(
				context.Background(),
				&OpsAlertRule{MetricType: tt.metricType},
				nil,
				time.Now().Add(-time.Minute),
				time.Now(),
				"",
				&groupID,
			)
			require.False(t, ok)
			require.Zero(t, value)
		})
	}
}
