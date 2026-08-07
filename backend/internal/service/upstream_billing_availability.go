package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
)

const (
	upstreamBillingAvailabilityModeAPIKeyQuota  = "api_key_quota"
	upstreamBillingAvailabilityModeSubscription = "subscription"
	upstreamBillingAvailabilityModeWallet       = "wallet"
	upstreamBillingAvailabilityUnitUSD          = "USD"
	upstreamBillingUsageEndpoint                = "/v1/usage"
	upstreamBillingUsageRequestTimeout          = 10 * time.Second
	upstreamBillingUsageMaxBodyBytes            = 1024 * 1024
)

type upstreamBillingAvailabilityResponse struct {
	Mode      string
	Remaining *float64
	Unit      string
	Unlimited bool
}

type upstreamUsageQuotaResponse struct {
	Remaining *float64 `json:"remaining"`
	Unit      string   `json:"unit"`
}

type upstreamUsageResponse struct {
	IsValid      *bool                       `json:"isValid"`
	IsActive     *bool                       `json:"is_active"`
	Mode         string                      `json:"mode"`
	Remaining    *float64                    `json:"remaining"`
	Unit         string                      `json:"unit"`
	Balance      *float64                    `json:"balance"`
	Quota        *upstreamUsageQuotaResponse `json:"quota"`
	Subscription json.RawMessage             `json:"subscription"`
}

type upstreamUsageProbeRequest struct {
	transport            HTTPUpstream
	probeURL             string
	apiKey               string
	proxyURL             string
	accountID            int64
	concurrency          int
	profile              HTTPUpstreamProfile
	tlsProfile           *tlsfingerprint.Profile
	applyHeaderOverrides func(http.Header)
}

func resolveUpstreamBillingProbeProfile(platform string) HTTPUpstreamProfile {
	if platform == PlatformOpenAI {
		return HTTPUpstreamProfileOpenAI
	}
	return HTTPUpstreamProfileDefault
}

func (s *UpstreamBillingProbeService) probeUpstreamUsageAvailability(
	ctx context.Context,
	account *Account,
	normalizedBaseURL string,
	apiKey string,
	proxyURL string,
	profile HTTPUpstreamProfile,
	tlsProfile *tlsfingerprint.Profile,
) (map[string]any, error) {
	if s == nil || s.accountTestService == nil || account == nil {
		return nil, fmt.Errorf("usage probe account is unavailable")
	}
	usageURL := buildOpenAIEndpointURL(normalizedBaseURL, upstreamBillingUsageEndpoint)
	body, err := fetchUpstreamUsageProbeResponse(ctx, upstreamUsageProbeRequest{
		transport:            s.accountTestService.httpUpstream,
		probeURL:             usageURL,
		apiKey:               apiKey,
		proxyURL:             proxyURL,
		accountID:            account.ID,
		concurrency:          account.Concurrency,
		profile:              profile,
		tlsProfile:           tlsProfile,
		applyHeaderOverrides: account.ApplyHeaderOverrides,
	})
	if err != nil {
		return nil, err
	}
	return parseUpstreamUsageAvailability(body), nil
}

func fetchUpstreamUsageProbeResponse(ctx context.Context, probe upstreamUsageProbeRequest) ([]byte, error) {
	if probe.transport == nil {
		return nil, fmt.Errorf("usage transport is unavailable")
	}
	usageCtx, cancel := context.WithTimeout(ctx, upstreamBillingUsageRequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(usageCtx, http.MethodGet, probe.probeURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build usage request: %w", err)
	}
	reqCtx := WithHTTPUpstreamProfile(req.Context(), probe.profile)
	req = req.WithContext(WithHTTPUpstreamRedirectsDisabled(reqCtx))
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+probe.apiKey)
	if probe.applyHeaderOverrides != nil {
		probe.applyHeaderOverrides(req.Header)
	}

	resp, err := probe.transport.DoWithTLS(
		req,
		probe.proxyURL,
		probe.accountID,
		probe.concurrency,
		probe.tlsProfile,
	)
	if err != nil {
		return nil, fmt.Errorf("request usage: %w", err)
	}
	if resp == nil || resp.Body == nil {
		return nil, fmt.Errorf("empty usage response")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("usage response status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, upstreamBillingUsageMaxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read usage response: %w", err)
	}
	if len(body) > upstreamBillingUsageMaxBodyBytes {
		return nil, fmt.Errorf("usage response is too large")
	}
	return body, nil
}

func parseUpstreamUsageAvailability(body []byte) map[string]any {
	var response upstreamUsageResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil
	}
	if (response.IsValid != nil && !*response.IsValid) ||
		(response.IsActive != nil && !*response.IsActive) {
		return nil
	}

	if response.Quota != nil && response.Quota.Remaining != nil {
		return sanitizeUpstreamBillingAvailability(&upstreamBillingAvailabilityResponse{
			Mode:      upstreamBillingAvailabilityModeAPIKeyQuota,
			Remaining: response.Quota.Remaining,
			Unit:      resolveUpstreamUsageUnit(response.Quota.Unit, response.Unit),
		})
	}
	if upstreamUsageHasSubscription(response.Subscription) {
		if response.Remaining == nil {
			return nil
		}
		if *response.Remaining < 0 {
			return sanitizeUpstreamBillingAvailability(&upstreamBillingAvailabilityResponse{
				Mode:      upstreamBillingAvailabilityModeSubscription,
				Unit:      resolveUpstreamUsageUnit(response.Unit),
				Unlimited: true,
			})
		}
		return sanitizeUpstreamBillingAvailability(&upstreamBillingAvailabilityResponse{
			Mode:      upstreamBillingAvailabilityModeSubscription,
			Remaining: response.Remaining,
			Unit:      resolveUpstreamUsageUnit(response.Unit),
		})
	}
	if response.Balance != nil {
		return sanitizeUpstreamBillingAvailability(&upstreamBillingAvailabilityResponse{
			Mode:      upstreamBillingAvailabilityModeWallet,
			Remaining: response.Balance,
			Unit:      resolveUpstreamUsageUnit(response.Unit),
		})
	}
	if response.Mode == "unrestricted" && response.Remaining != nil {
		return sanitizeUpstreamBillingAvailability(&upstreamBillingAvailabilityResponse{
			Mode:      upstreamBillingAvailabilityModeWallet,
			Remaining: response.Remaining,
			Unit:      resolveUpstreamUsageUnit(response.Unit),
		})
	}
	return nil
}

func upstreamUsageHasSubscription(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

func resolveUpstreamUsageUnit(candidates ...string) string {
	for _, candidate := range candidates {
		if unit := strings.ToUpper(strings.TrimSpace(candidate)); unit != "" {
			return unit
		}
	}
	return upstreamBillingAvailabilityUnitUSD
}

func sanitizeUpstreamBillingAvailability(value *upstreamBillingAvailabilityResponse) map[string]any {
	if value == nil || value.Unit != upstreamBillingAvailabilityUnitUSD {
		return nil
	}
	switch value.Mode {
	case upstreamBillingAvailabilityModeAPIKeyQuota,
		upstreamBillingAvailabilityModeSubscription,
		upstreamBillingAvailabilityModeWallet:
	default:
		return nil
	}

	data := map[string]any{
		"mode": value.Mode,
		"unit": value.Unit,
	}
	if value.Unlimited {
		if value.Mode != upstreamBillingAvailabilityModeSubscription {
			return nil
		}
		data["unlimited"] = true
		return data
	}
	if value.Remaining == nil || math.IsNaN(*value.Remaining) || math.IsInf(*value.Remaining, 0) {
		return nil
	}
	if value.Mode != upstreamBillingAvailabilityModeWallet && *value.Remaining < 0 {
		return nil
	}
	data["remaining"] = *value.Remaining
	return data
}
