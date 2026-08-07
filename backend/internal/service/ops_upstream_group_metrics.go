package service

import (
	"context"
	"math"
	"time"
)

const (
	OpsAlertMetricUpstreamGroupRemainingQuota = "upstream_group_remaining_quota"
	OpsAlertMetricUpstreamGroupRateAboveRatio = "upstream_group_rate_above_ratio"
)

// OpsUpstreamGroupMetrics 是分组级上游额度与倍率预警的统一计算结果。
type OpsUpstreamGroupMetrics struct {
	GroupID             int64   `json:"group_id"`
	GroupRateMultiplier float64 `json:"group_rate_multiplier"`
	AccountCount        int     `json:"account_count"`
	QuotaAccountCount   int     `json:"quota_account_count"`
	RateAccountCount    int     `json:"rate_account_count"`
	TotalRemainingQuota float64 `json:"total_remaining_quota"`
	RateAboveRatio      float64 `json:"rate_above_ratio"`
}

type upstreamAlertAccountSnapshot struct {
	remainingQuota *float64
	rateMultiplier *float64
}

// GetUpstreamGroupMetrics 动态读取分组当前账号，避免告警范围与账号绑定关系漂移。
func (s *OpsService) GetUpstreamGroupMetrics(ctx context.Context, groupID int64) (*OpsUpstreamGroupMetrics, bool) {
	if s == nil || s.accountRepo == nil || groupID <= 0 {
		return nil, false
	}
	accounts, err := s.accountRepo.ListByGroup(ctx, groupID)
	if err != nil || len(accounts) == 0 {
		return nil, false
	}

	groupRate, ok := groupRateFromAccounts(accounts, groupID)
	if !ok {
		return nil, false
	}
	metrics := &OpsUpstreamGroupMetrics{
		GroupID:             groupID,
		GroupRateMultiplier: groupRate,
		AccountCount:        len(accounts),
	}
	useUnifiedQuota := s.quotaPoolRepo != nil
	if useUnifiedQuota {
		summary, summaryErr := s.quotaPoolRepo.GetGroupQuotaSummary(ctx, groupID)
		if summaryErr != nil || summary == nil {
			return nil, false
		}
		metrics.TotalRemainingQuota = summary.TotalRemaining
		metrics.QuotaAccountCount = summary.CoveredAccountCount
	}
	now := time.Now()
	rateAboveCount := 0
	for i := range accounts {
		snapshot := readUpstreamAlertAccountSnapshot(&accounts[i], now)
		if !useUnifiedQuota && snapshot.remainingQuota != nil {
			metrics.QuotaAccountCount++
			metrics.TotalRemainingQuota += *snapshot.remainingQuota
		}
		if snapshot.rateMultiplier != nil {
			metrics.RateAccountCount++
			if *snapshot.rateMultiplier > groupRate {
				rateAboveCount++
			}
		}
	}
	if metrics.RateAccountCount > 0 {
		metrics.RateAboveRatio = float64(rateAboveCount) / float64(metrics.RateAccountCount) * 100
	}
	return metrics, true
}

func groupRateFromAccounts(accounts []Account, groupID int64) (float64, bool) {
	for i := range accounts {
		for _, group := range accounts[i].Groups {
			if group != nil && group.ID == groupID && group.RateMultiplier >= 0 {
				return group.RateMultiplier, true
			}
		}
	}
	return 0, false
}

func readUpstreamAlertAccountSnapshot(account *Account, now time.Time) upstreamAlertAccountSnapshot {
	if account == nil {
		return upstreamAlertAccountSnapshot{}
	}
	snapshot := upstreamAlertAccountSnapshot{}
	probe, hasProbe := account.Extra[UpstreamBillingProbeExtraKey]
	decodedProbe := decodeUpstreamBillingProbeSnapshot(account.Extra)
	if upstreamAlertProbeIsFresh(decodedProbe, now) {
		data := decodedProbe.Data
		if rate, ok := firstNumber(data, "effective_rate_multiplier", "resolved_rate_multiplier"); ok && rate >= 0 {
			snapshot.rateMultiplier = &rate
		}
		if remaining, ok := remainingQuotaFromData(data); ok && remaining >= 0 {
			snapshot.remainingQuota = &remaining
		}
	}

	// 账号本地 quota_limit/quota_used 是现有 API Key 额度真源，作为未提供余额字段时的兼容回退。
	if snapshot.remainingQuota == nil {
		limit := account.GetQuotaLimit()
		if limit > 0 {
			remaining := math.Max(0, limit-account.GetQuotaUsed())
			snapshot.remainingQuota = &remaining
		}
	}
	if snapshot.rateMultiplier == nil && (!hasProbe || probe == nil) {
		rate := account.BillingRateMultiplier()
		snapshot.rateMultiplier = &rate
	}
	return snapshot
}

func upstreamAlertProbeIsFresh(snapshot *UpstreamBillingProbeSnapshot, now time.Time) bool {
	if snapshot == nil || (snapshot.Status != UpstreamBillingProbeStatusOK && snapshot.Status != UpstreamBillingProbeStatusFailed) {
		return false
	}
	if snapshot.ReceivedAt == nil || snapshot.ReceivedAt.IsZero() || snapshot.FreshUntil == nil || snapshot.FreshUntil.IsZero() {
		return false
	}
	return !now.Before(*snapshot.ReceivedAt) && now.Before(*snapshot.FreshUntil)
}

func firstNumber(values map[string]any, keys ...string) (float64, bool) {
	for _, key := range keys {
		if value, ok := resolveAccountExtraNumber(values, key); ok && !math.IsNaN(value) && !math.IsInf(value, 0) {
			return value, true
		}
	}
	return 0, false
}
