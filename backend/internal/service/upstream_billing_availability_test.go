package service

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseUpstreamUsageAvailability(t *testing.T) {
	tests := []struct {
		name string
		body string
		want map[string]any
	}{
		{
			name: "API key quota takes priority",
			body: `{"isValid":true,"mode":"quota_limited","remaining":7.5,"unit":"USD","balance":99,"quota":{"remaining":7.5,"unit":"USD"}}`,
			want: map[string]any{"mode": "api_key_quota", "remaining": 7.5, "unit": "USD"},
		},
		{
			name: "subscription remaining",
			body: `{"isValid":true,"mode":"unrestricted","remaining":15.5,"unit":"USD","subscription":{"daily_usage_usd":4.5}}`,
			want: map[string]any{"mode": "subscription", "remaining": 15.5, "unit": "USD"},
		},
		{
			name: "unlimited subscription",
			body: `{"isValid":true,"mode":"unrestricted","remaining":-1,"unit":"USD","subscription":{}}`,
			want: map[string]any{"mode": "subscription", "unit": "USD", "unlimited": true},
		},
		{
			name: "wallet balance",
			body: `{"isValid":true,"mode":"unrestricted","remaining":23.45,"unit":"USD","balance":23.45}`,
			want: map[string]any{"mode": "wallet", "remaining": 23.45, "unit": "USD"},
		},
		{
			name: "wallet falls back to top-level remaining",
			body: `{"mode":"unrestricted","remaining":8,"unit":"usd"}`,
			want: map[string]any{"mode": "wallet", "remaining": float64(8), "unit": "USD"},
		},
		{name: "inactive key is ignored", body: `{"isValid":false,"balance":10,"unit":"USD"}`},
		{name: "negative quota is ignored", body: `{"quota":{"remaining":-1,"unit":"USD"}}`},
		{name: "unsupported unit is ignored", body: `{"mode":"unrestricted","balance":10,"unit":"EUR"}`},
		{name: "malformed response is ignored", body: `{`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, parseUpstreamUsageAvailability([]byte(tt.body)))
		})
	}
}

func TestUpstreamBillingProbeLoadsAvailabilityFromUsageEndpoint(t *testing.T) {
	account := &Account{
		ID:          31,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeAPIKey,
		Status:      StatusActive,
		Concurrency: 2,
		Credentials: map[string]any{
			"api_key":  "sk-sensitive",
			"base_url": "https://upstream.example",
		},
		Extra: map[string]any{UpstreamBillingProbeEnabledExtraKey: true},
	}
	repo := &upstreamBillingProbeAccountRepo{accounts: map[int64]*Account{account.ID: account}}
	upstream := &httpUpstreamRecorder{responses: []*http.Response{
		upstreamBillingTestResponse(http.StatusOK, `{
			"object":"sub2api.key_billing",
			"schema_version":1,
			"billing_scope":"token",
			"group_rate_multiplier":0.8,
			"resolved_rate_multiplier":0.8,
			"peak_rate_enabled":false,
			"effective_rate_multiplier":0.8,
			"observed_at":"2026-07-13T01:00:00Z"
		}`),
		upstreamBillingTestResponse(http.StatusOK, `{
			"mode":"unrestricted",
			"isValid":true,
			"remaining":23.45,
			"unit":"USD",
			"balance":23.45
		}`),
	}}
	svc := newUpstreamBillingProbeTestService(repo, upstream, &upstreamBillingProbeSettingRepo{})

	snapshot, err := svc.ProbeAccount(context.Background(), account.ID)

	require.NoError(t, err)
	require.Equal(t, UpstreamBillingProbeStatusOK, snapshot.Status)
	require.Equal(t, map[string]any{
		"mode":      "wallet",
		"remaining": 23.45,
		"unit":      "USD",
	}, snapshot.Data["availability"])
	require.Len(t, upstream.requests, 2)
	require.Equal(t, "https://upstream.example/v1/sub2api/billing", upstream.requests[0].URL.String())
	require.Equal(t, "https://upstream.example/v1/usage", upstream.requests[1].URL.String())
	for _, req := range upstream.requests {
		require.Equal(t, http.MethodGet, req.Method)
		require.Equal(t, "Bearer sk-sensitive", req.Header.Get("Authorization"))
		require.True(t, HTTPUpstreamRedirectsDisabled(req.Context()))
		require.Equal(t, HTTPUpstreamProfileOpenAI, HTTPUpstreamProfileFromContext(req.Context()))
	}
}

func TestUpstreamBillingProbeKeepsRateWhenUsageEndpointFails(t *testing.T) {
	account := &Account{
		ID:          32,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeAPIKey,
		Status:      StatusActive,
		Concurrency: 1,
		Credentials: map[string]any{
			"api_key":  "sk-sensitive",
			"base_url": "https://upstream.example",
		},
		Extra: map[string]any{UpstreamBillingProbeEnabledExtraKey: true},
	}
	repo := &upstreamBillingProbeAccountRepo{accounts: map[int64]*Account{account.ID: account}}
	upstream := &httpUpstreamRecorder{responses: []*http.Response{
		upstreamBillingTestResponse(http.StatusOK, `{
			"object":"sub2api.key_billing",
			"schema_version":1,
			"billing_scope":"token",
			"group_rate_multiplier":0.8,
			"resolved_rate_multiplier":0.8,
			"peak_rate_enabled":false,
			"effective_rate_multiplier":0.8,
			"observed_at":"2026-07-13T01:00:00Z"
		}`),
		upstreamBillingTestResponse(http.StatusInternalServerError, `{"error":"temporary"}`),
	}}
	svc := newUpstreamBillingProbeTestService(repo, upstream, &upstreamBillingProbeSettingRepo{})

	snapshot, err := svc.ProbeAccount(context.Background(), account.ID)

	require.NoError(t, err)
	require.Equal(t, UpstreamBillingProbeStatusOK, snapshot.Status)
	require.Equal(t, 0.8, snapshot.Data["resolved_rate_multiplier"])
	require.NotContains(t, snapshot.Data, "availability")
	require.Len(t, upstream.requests, 2)
}

func upstreamBillingTestResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
