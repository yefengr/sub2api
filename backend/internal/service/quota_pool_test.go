package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
)

type quotaPoolRepositoryStub struct {
	QuotaPoolRepository
	pool        *QuotaPool
	created     *QuotaPool
	boundID     int64
	boundPoolID *int64
	updateErr   error
	listCalls   int
}

func (s *quotaPoolRepositoryStub) Create(_ context.Context, pool *QuotaPool) error {
	copy := *pool
	copy.ID = 1
	s.pool = &copy
	s.created = &copy
	*pool = copy
	return nil
}

func (s *quotaPoolRepositoryStub) GetByID(_ context.Context, _ int64) (*QuotaPool, error) {
	if s.pool == nil {
		return nil, ErrQuotaPoolNotFound
	}
	copy := *s.pool
	return &copy, nil
}

func (s *quotaPoolRepositoryStub) Update(_ context.Context, pool *QuotaPool) error {
	if s.updateErr != nil {
		return s.updateErr
	}
	copy := *pool
	s.pool = &copy
	return nil
}

func (s *quotaPoolRepositoryStub) SetAccountPool(_ context.Context, accountID int64, poolID *int64) error {
	s.boundID = accountID
	s.boundPoolID = poolID
	return nil
}

func (s *quotaPoolRepositoryStub) List(_ context.Context, _, _ string, _, _ int) ([]*QuotaPool, int, error) {
	s.listCalls++
	return nil, 0, nil
}

type quotaPoolAccountRepositoryStub struct {
	AccountRepository
	accounts map[int64]*Account
}

func (s *quotaPoolAccountRepositoryStub) GetByID(_ context.Context, id int64) (*Account, error) {
	account := s.accounts[id]
	if account == nil {
		return nil, ErrAccountNotFound
	}
	copy := *account
	return &copy, nil
}

type quotaPoolEncryptorStub struct{}

func (quotaPoolEncryptorStub) Encrypt(value string) (string, error) {
	return "cipher:" + value, nil
}

func (quotaPoolEncryptorStub) Decrypt(value string) (string, error) {
	return strings.TrimPrefix(value, "cipher:"), nil
}

type quotaPoolHTTPStub struct {
	response    *http.Response
	err         error
	request     *http.Request
	proxyURL    string
	accountID   int64
	concurrency int
	tlsProfile  *tlsfingerprint.Profile
}

func (s *quotaPoolHTTPStub) Do(req *http.Request, proxyURL string, accountID int64, concurrency int) (*http.Response, error) {
	return s.DoWithTLS(req, proxyURL, accountID, concurrency, nil)
}

func (s *quotaPoolHTTPStub) DoWithTLS(
	req *http.Request,
	proxyURL string,
	accountID int64,
	concurrency int,
	tlsProfile *tlsfingerprint.Profile,
) (*http.Response, error) {
	s.request = req
	s.proxyURL = proxyURL
	s.accountID = accountID
	s.concurrency = concurrency
	s.tlsProfile = tlsProfile
	return s.response, s.err
}

func TestQuotaPoolCreateManualDoesNotRequireProbeCredentials(t *testing.T) {
	repo := &quotaPoolRepositoryStub{}
	svc := NewQuotaPoolService(repo, quotaPoolEncryptorStub{}, nil, nil)
	defer svc.Stop()

	pool, err := svc.Create(context.Background(), QuotaPoolCreateInput{
		Name: "shared", Platform: PlatformOpenAI,
		CredentialSource: QuotaPoolCredentialSourceStandalone,
		QuotaSource:      QuotaPoolSourceManual,
		TotalLimit:       100,
		Enabled:          true,
	})

	require.NoError(t, err)
	require.Equal(t, "manual", pool.ProbeStatus)
	require.Equal(t, 100.0, pool.RemainingQuota)
	require.False(t, pool.HasProbeCredentials)
}

func TestQuotaPoolCreateAutomaticStandaloneRequiresEndpointAndKey(t *testing.T) {
	svc := NewQuotaPoolService(&quotaPoolRepositoryStub{}, quotaPoolEncryptorStub{}, nil, nil)
	defer svc.Stop()

	_, err := svc.Create(context.Background(), QuotaPoolCreateInput{
		Name: "shared", Platform: PlatformOpenAI,
		CredentialSource: QuotaPoolCredentialSourceStandalone,
		QuotaSource:      QuotaPoolSourceAuto,
		Enabled:          true,
	})

	require.ErrorContains(t, err, "probe_base_url")
}

func TestQuotaPoolBindAccountRequiresMatchingPlatform(t *testing.T) {
	poolID := int64(9)
	repo := &quotaPoolRepositoryStub{pool: &QuotaPool{ID: poolID, Platform: PlatformOpenAI}}
	accounts := &quotaPoolAccountRepositoryStub{accounts: map[int64]*Account{
		3: {ID: 3, Platform: PlatformAnthropic},
	}}
	svc := NewQuotaPoolService(repo, nil, accounts, nil)
	defer svc.Stop()

	err := svc.BindAccount(context.Background(), 3, &poolID)

	require.ErrorContains(t, err, "platform")
	require.Zero(t, repo.boundID)
}

func TestQuotaPoolProbeStandalonePersistsSnapshot(t *testing.T) {
	endpoint := "https://example.com/billing"
	repo := &quotaPoolRepositoryStub{pool: &QuotaPool{
		ID: 7, Name: "auto", Platform: PlatformOpenAI, Enabled: true,
		CredentialSource:     QuotaPoolCredentialSourceStandalone,
		ProbeBaseURL:         &endpoint,
		ProbeAPIKeyEncrypted: "cipher:secret",
		QuotaSource:          QuotaPoolSourceAuto,
	}}
	httpStub := &quotaPoolHTTPStub{response: &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"data":{"availability":{"mode":"wallet","unit":"USD","remaining":40},"total_limit":100,"total_used":60}}`)),
	}}
	accountTest := &AccountTestService{
		httpUpstream: httpStub,
		cfg: &config.Config{Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{AllowInsecureHTTP: false},
		}},
	}
	svc := NewQuotaPoolService(repo, quotaPoolEncryptorStub{}, nil, accountTest)
	defer svc.Stop()

	pool, err := svc.Probe(context.Background(), 7)

	require.NoError(t, err)
	require.Equal(t, "ok", pool.ProbeStatus)
	require.Equal(t, 40.0, pool.RemainingQuota)
	require.Zero(t, pool.TotalLimit)
	require.Zero(t, pool.TotalUsed)
	require.NotNil(t, pool.FreshUntil)
	require.Equal(t, "Bearer secret", httpStub.request.Header.Get("Authorization"))
	require.Equal(t, endpoint, httpStub.request.URL.String())
}

func TestQuotaPoolProbeAccountUsesSharedUsageProbe(t *testing.T) {
	poolID := int64(8)
	accountID := int64(31)
	proxyID := int64(9)
	repo := &quotaPoolRepositoryStub{pool: &QuotaPool{
		ID: poolID, Name: "auto-account", Platform: PlatformOpenAI, Enabled: true,
		CredentialSource: QuotaPoolCredentialSourceAccount,
		SourceAccountID:  &accountID,
		QuotaSource:      QuotaPoolSourceAuto,
	}}
	accounts := &quotaPoolAccountRepositoryStub{accounts: map[int64]*Account{
		accountID: {
			ID: accountID, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Concurrency: 3,
			Credentials: map[string]any{
				"base_url": "https://upstream.example/v1",
				"api_key":  "sk-sensitive",
			},
			ProxyID: &proxyID,
			Proxy: &Proxy{
				ID: proxyID, Protocol: "http", Host: "proxy.example", Port: 8080,
			},
		},
	}}
	httpStub := &quotaPoolHTTPStub{response: &http.Response{
		StatusCode: http.StatusOK,
		Body: io.NopCloser(strings.NewReader(`{
			"mode":"unrestricted",
			"isValid":true,
			"remaining":40,
			"unit":"USD",
			"balance":40
		}`)),
	}}
	accountTest := &AccountTestService{
		httpUpstream: httpStub,
		cfg: &config.Config{Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{AllowInsecureHTTP: false},
		}},
	}
	svc := NewQuotaPoolService(repo, quotaPoolEncryptorStub{}, accounts, accountTest)
	defer svc.Stop()

	pool, err := svc.Probe(context.Background(), poolID)

	require.NoError(t, err)
	require.Equal(t, "ok", pool.ProbeStatus)
	require.Equal(t, 40.0, pool.RemainingQuota)
	require.Equal(t, "https://upstream.example/v1/usage", httpStub.request.URL.String())
	require.Equal(t, "Bearer sk-sensitive", httpStub.request.Header.Get("Authorization"))
	require.Equal(t, "http://proxy.example:8080", httpStub.proxyURL)
	require.Equal(t, accountID, httpStub.accountID)
	require.Equal(t, 3, httpStub.concurrency)
	require.True(t, HTTPUpstreamRedirectsDisabled(httpStub.request.Context()))
	require.Equal(t, HTTPUpstreamProfileOpenAI, HTTPUpstreamProfileFromContext(httpStub.request.Context()))
}

func TestQuotaPoolAutomaticRefreshSkipsWhenLeaderLockIsHeld(t *testing.T) {
	repo := &quotaPoolRepositoryStub{}
	lock := &fakeLeaderLockCache{}
	lock.owners = map[string]string{quotaPoolProbeLeaderLockKey: "peer"}
	svc := NewQuotaPoolService(repo, nil, nil, nil)
	svc.SetLeaderLock(lock, nil)

	svc.runAutomaticRefreshCycle(context.Background())

	require.Zero(t, repo.listCalls)
}

func TestQuotaPoolProbeFailurePersistsFailedStatus(t *testing.T) {
	endpoint := "https://example.com/billing"
	repo := &quotaPoolRepositoryStub{pool: &QuotaPool{
		ID: 8, Name: "auto", Platform: PlatformOpenAI, Enabled: true,
		CredentialSource:     QuotaPoolCredentialSourceStandalone,
		ProbeBaseURL:         &endpoint,
		ProbeAPIKeyEncrypted: "cipher:secret",
		QuotaSource:          QuotaPoolSourceAuto,
	}}
	httpStub := &quotaPoolHTTPStub{err: errors.New("upstream unavailable")}
	accountTest := &AccountTestService{
		httpUpstream: httpStub,
		cfg: &config.Config{Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{AllowInsecureHTTP: false},
		}},
	}
	svc := NewQuotaPoolService(repo, quotaPoolEncryptorStub{}, nil, accountTest)
	defer svc.Stop()

	pool, err := svc.Probe(context.Background(), 8)

	require.ErrorContains(t, err, "upstream unavailable")
	require.Equal(t, "failed", pool.ProbeStatus)
	require.Contains(t, pool.LastError, "upstream unavailable")
	require.Nil(t, pool.FreshUntil)
}

func TestQuotaPoolExhaustionAndAccountOverride(t *testing.T) {
	now := time.Now().UTC()
	freshUntil := now.Add(time.Minute)
	staleUntil := now.Add(-time.Minute)

	require.True(t, (&QuotaPool{Enabled: false}).IsExhausted(now))
	require.True(t, (&QuotaPool{Enabled: true, QuotaSource: QuotaPoolSourceManual, TotalLimit: 10, TotalUsed: 10}).IsExhausted(now))
	require.False(t, (&QuotaPool{Enabled: true, QuotaSource: QuotaPoolSourceAuto, TotalLimit: 10, TotalUsed: 10}).IsExhausted(now))
	require.True(t, (&QuotaPool{Enabled: true, QuotaSource: QuotaPoolSourceAuto, ProbeStatus: "ok", FreshUntil: &freshUntil}).IsExhausted(now))
	require.False(t, (&QuotaPool{Enabled: true, QuotaSource: QuotaPoolSourceAuto, ProbeStatus: "ok", FreshUntil: &staleUntil}).IsExhausted(now))

	poolID := int64(1)
	account := &Account{
		QuotaPoolID: &poolID,
		Extra: map[string]any{
			"quota_limit": 10.0,
			"quota_used":  10.0,
		},
	}
	require.False(t, account.HasAnyQuotaLimit())
	require.False(t, account.IsQuotaExceeded())
	account.QuotaPoolExhausted = true
	require.True(t, account.IsQuotaExceeded())
}
