package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/google/uuid"
)

var (
	ErrQuotaPoolNotFound = infraerrors.NotFound("QUOTA_POOL_NOT_FOUND", "quota pool not found")
	ErrQuotaPoolExceeded = infraerrors.Forbidden("QUOTA_POOL_EXHAUSTED", "quota pool exhausted")
	ErrQuotaPoolInUse    = infraerrors.Conflict("QUOTA_POOL_IN_USE", "quota pool is still bound to accounts")
)

const (
	QuotaPoolCredentialSourceAccount    = "account"
	QuotaPoolCredentialSourceStandalone = "standalone"
	QuotaPoolSourceManual               = "manual"
	QuotaPoolSourceAuto                 = "auto"
	quotaPoolStandaloneProbeConcurrency = 1
)

type QuotaPool struct {
	ID                   int64      `json:"id"`
	Name                 string     `json:"name"`
	Platform             string     `json:"platform"`
	CredentialSource     string     `json:"credential_source"`
	SourceAccountID      *int64     `json:"source_account_id,omitempty"`
	ProbeBaseURL         *string    `json:"probe_base_url,omitempty"`
	ProbeAPIKeyEncrypted string     `json:"-"`
	HasProbeCredentials  bool       `json:"has_probe_credentials"`
	QuotaSource          string     `json:"quota_source"`
	TotalLimit           float64    `json:"total_limit"`
	TotalUsed            float64    `json:"total_used"`
	RemainingQuota       float64    `json:"remaining_quota"`
	LastProbeAt          *time.Time `json:"last_probe_at,omitempty"`
	FreshUntil           *time.Time `json:"fresh_until,omitempty"`
	ProbeStatus          string     `json:"probe_status"`
	LastError            string     `json:"last_error,omitempty"`
	Enabled              bool       `json:"enabled"`
	Version              int64      `json:"version"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
	AccountCount         int        `json:"account_count"`
}

type QuotaPoolCreateInput struct {
	Name             string
	Platform         string
	CredentialSource string
	SourceAccountID  *int64
	ProbeBaseURL     *string
	ProbeAPIKey      string
	QuotaSource      string
	TotalLimit       float64
	Enabled          bool
}

type QuotaPoolUpdateInput struct {
	Name             *string
	CredentialSource *string
	SourceAccountID  **int64
	ProbeBaseURL     **string
	ProbeAPIKey      *string
	QuotaSource      *string
	TotalLimit       *float64
	Enabled          *bool
}

type QuotaPoolRepository interface {
	Create(ctx context.Context, pool *QuotaPool) error
	GetByID(ctx context.Context, id int64) (*QuotaPool, error)
	Update(ctx context.Context, pool *QuotaPool) error
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context, platform, search string, page, pageSize int) ([]*QuotaPool, int, error)
	ListByIDs(ctx context.Context, ids []int64) ([]*QuotaPool, error)
	SetAccountPool(ctx context.Context, accountID int64, poolID *int64) error
	GetAccountPoolID(ctx context.Context, accountID int64) (*int64, error)
	GetGroupQuotaSummary(ctx context.Context, groupID int64) (*GroupQuotaSummary, error)
	IncrementUsage(ctx context.Context, poolID int64, amount float64) (*QuotaPoolUsageState, error)
}

type QuotaPoolUsageState struct {
	TotalUsed      float64
	TotalLimit     float64
	RemainingQuota float64
}

type GroupQuotaSummary struct {
	GroupID             int64     `json:"group_id"`
	AccountCount        int       `json:"account_count"`
	CoveredAccountCount int       `json:"covered_account_count"`
	TotalRemaining      float64   `json:"total_remaining"`
	QuotaStatus         string    `json:"quota_status"`
	PoolCount           int       `json:"pool_count"`
	UnboundAccountCount int       `json:"unbound_account_count"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type QuotaPoolService struct {
	repo               QuotaPoolRepository
	encryptor          SecretEncryptor
	accountRepo        AccountRepository
	accountTestService *AccountTestService
	parentCtx          context.Context
	parentCancel       context.CancelFunc
	wg                 sync.WaitGroup
	cycleMu            sync.Mutex
	lockCache          LeaderLockCache
	db                 *sql.DB
	instanceID         string
}

type quotaPoolProbeCredentials struct {
	baseURL string
	apiKey  string
	account *Account
}

func NewQuotaPoolService(repo QuotaPoolRepository, encryptor SecretEncryptor, accountRepo AccountRepository, accountTestService *AccountTestService) *QuotaPoolService {
	ctx, cancel := context.WithCancel(context.Background())
	return &QuotaPoolService{
		repo: repo, encryptor: encryptor, accountRepo: accountRepo,
		accountTestService: accountTestService, parentCtx: ctx, parentCancel: cancel,
		instanceID: uuid.NewString(),
	}
}

func ProvideQuotaPoolService(
	repo QuotaPoolRepository,
	encryptor SecretEncryptor,
	accountRepo AccountRepository,
	accountTestService *AccountTestService,
	lockCache LeaderLockCache,
	db *sql.DB,
) *QuotaPoolService {
	service := NewQuotaPoolService(repo, encryptor, accountRepo, accountTestService)
	service.SetLeaderLock(lockCache, db)
	service.Start()
	return service
}

func (s *QuotaPoolService) Create(ctx context.Context, in QuotaPoolCreateInput) (*QuotaPool, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("quota pool repository is unavailable")
	}
	if err := validateQuotaPoolInput(in.Name, in.Platform, in.CredentialSource, in.QuotaSource, in.TotalLimit); err != nil {
		return nil, err
	}
	if err := s.validateProbeConfiguration(ctx, in.Platform, in.CredentialSource, in.SourceAccountID, in.ProbeBaseURL, in.ProbeAPIKey, in.QuotaSource); err != nil {
		return nil, err
	}
	encrypted, err := s.encryptProbeKey(in.ProbeAPIKey)
	if err != nil {
		return nil, err
	}
	pool := &QuotaPool{
		Name: in.Name, Platform: in.Platform, CredentialSource: in.CredentialSource,
		SourceAccountID: in.SourceAccountID, ProbeBaseURL: in.ProbeBaseURL,
		QuotaSource: in.QuotaSource, TotalLimit: in.TotalLimit,
		Enabled: in.Enabled, ProbeStatus: "unknown",
	}
	if in.QuotaSource == QuotaPoolSourceManual {
		pool.ProbeStatus = "manual"
		pool.RemainingQuota = in.TotalLimit
	} else {
		pool.TotalLimit = 0
	}
	pool.HasProbeCredentials = encrypted != ""
	pool.LastError = ""
	pool.ProbeBaseURL = normalizeOptionalString(in.ProbeBaseURL)
	pool.ProbeAPIKeyEncrypted = encrypted
	if err := s.repo.Create(ctx, pool); err != nil {
		return nil, err
	}
	return pool, nil
}

func (s *QuotaPoolService) Get(ctx context.Context, id int64) (*QuotaPool, error) {
	if id <= 0 {
		return nil, fmt.Errorf("invalid quota pool id")
	}
	return s.repo.GetByID(ctx, id)
}

func (s *QuotaPoolService) List(ctx context.Context, platform, search string, page, pageSize int) ([]*QuotaPool, int, error) {
	return s.repo.List(ctx, platform, search, page, pageSize)
}

func (s *QuotaPoolService) Update(ctx context.Context, id int64, in QuotaPoolUpdateInput) (*QuotaPool, error) {
	pool, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	previousQuotaSource := pool.QuotaSource
	if in.Name != nil {
		pool.Name = strings.TrimSpace(*in.Name)
	}
	if in.CredentialSource != nil {
		pool.CredentialSource = strings.TrimSpace(*in.CredentialSource)
	}
	if in.SourceAccountID != nil {
		pool.SourceAccountID = *in.SourceAccountID
	}
	if in.ProbeBaseURL != nil {
		pool.ProbeBaseURL = normalizeOptionalString(*in.ProbeBaseURL)
	}
	if in.QuotaSource != nil {
		pool.QuotaSource = strings.TrimSpace(*in.QuotaSource)
	}
	if in.TotalLimit != nil {
		pool.TotalLimit = *in.TotalLimit
	}
	if in.Enabled != nil {
		pool.Enabled = *in.Enabled
	}
	if in.ProbeAPIKey != nil && strings.TrimSpace(*in.ProbeAPIKey) != "" {
		if poolProbeKey, encryptErr := s.encryptProbeKey(*in.ProbeAPIKey); encryptErr != nil {
			return nil, encryptErr
		} else {
			pool.ProbeAPIKeyEncrypted = poolProbeKey
			pool.HasProbeCredentials = poolProbeKey != ""
		}
	}
	if pool.QuotaSource == QuotaPoolSourceAuto {
		pool.TotalLimit = 0
	}
	if err := validateQuotaPoolInput(pool.Name, pool.Platform, pool.CredentialSource, pool.QuotaSource, pool.TotalLimit); err != nil {
		return nil, err
	}
	if err := s.validateProbeConfiguration(ctx, pool.Platform, pool.CredentialSource, pool.SourceAccountID, pool.ProbeBaseURL, pool.ProbeAPIKeyEncrypted, pool.QuotaSource); err != nil {
		return nil, err
	}
	if pool.QuotaSource == QuotaPoolSourceManual {
		pool.ProbeStatus = "manual"
		pool.LastError = ""
		pool.LastProbeAt = nil
		pool.FreshUntil = nil
		pool.RemainingQuota = pool.TotalLimit - pool.TotalUsed
		if pool.RemainingQuota < 0 {
			pool.RemainingQuota = 0
		}
	} else if previousQuotaSource != QuotaPoolSourceAuto {
		pool.ProbeStatus = "unknown"
		pool.LastError = ""
		pool.LastProbeAt = nil
		pool.FreshUntil = nil
		pool.RemainingQuota = 0
	}
	if err := s.repo.Update(ctx, pool); err != nil {
		return nil, err
	}
	return pool, nil
}

func (s *QuotaPoolService) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}

func (s *QuotaPoolService) BindAccount(ctx context.Context, accountID int64, poolID *int64) error {
	if accountID <= 0 {
		return fmt.Errorf("invalid account id")
	}
	if poolID != nil && *poolID <= 0 {
		return fmt.Errorf("invalid quota pool id")
	}
	if poolID != nil {
		pool, err := s.repo.GetByID(ctx, *poolID)
		if err != nil {
			return err
		}
		if s.accountRepo == nil {
			return fmt.Errorf("account repository is unavailable")
		}
		account, err := s.accountRepo.GetByID(ctx, accountID)
		if err != nil {
			return err
		}
		if account.Platform != pool.Platform {
			return fmt.Errorf("account platform must match quota pool platform")
		}
		if !account.IsAPIKeyOrBedrock() {
			return fmt.Errorf("only API key or Bedrock accounts can join a quota pool")
		}
	}
	return s.repo.SetAccountPool(ctx, accountID, poolID)
}

func (s *QuotaPoolService) GetGroupSummary(ctx context.Context, groupID int64) (*GroupQuotaSummary, error) {
	return s.repo.GetGroupQuotaSummary(ctx, groupID)
}

func (s *QuotaPoolService) Probe(ctx context.Context, id int64) (*QuotaPool, error) {
	pool, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if pool.QuotaSource == QuotaPoolSourceManual {
		return nil, fmt.Errorf("manual quota pool does not support automatic probe")
	}
	remaining, err := s.fetchQuota(ctx, pool)
	now := time.Now().UTC()
	pool.LastProbeAt = &now
	if err != nil {
		pool.ProbeStatus = "failed"
		pool.LastError = err.Error()
		pool.FreshUntil = nil
		if updateErr := s.repo.Update(ctx, pool); updateErr != nil {
			return nil, updateErr
		}
		return pool, err
	}
	pool.ProbeStatus = "ok"
	pool.LastError = ""
	freshUntil := now.Add(2 * quotaPoolProbeInterval)
	pool.FreshUntil = &freshUntil
	pool.RemainingQuota = remaining
	if err := s.repo.Update(ctx, pool); err != nil {
		return nil, err
	}
	return pool, nil
}

func (s *QuotaPoolService) fetchQuota(ctx context.Context, pool *QuotaPool) (float64, error) {
	if s.accountTestService == nil || s.accountTestService.httpUpstream == nil {
		return 0, fmt.Errorf("quota probe transport is unavailable")
	}
	credentials, err := s.resolveProbeCredentials(ctx, pool)
	if err != nil {
		return 0, err
	}
	validatedURL, err := s.accountTestService.validateUpstreamBaseURL(credentials.baseURL)
	if err != nil {
		return 0, err
	}
	probeURL := validatedURL
	profile := resolveUpstreamBillingProbeProfile(pool.Platform)
	proxyURL := ""
	accountID := int64(0)
	concurrency := quotaPoolStandaloneProbeConcurrency
	var tlsProfile *tlsfingerprint.Profile
	var applyHeaderOverrides func(http.Header)
	if credentials.account != nil {
		account := credentials.account
		probeURL = buildOpenAIEndpointURL(validatedURL, upstreamBillingUsageEndpoint)
		profile = resolveUpstreamBillingProbeProfile(account.Platform)
		accountID = account.ID
		concurrency = account.Concurrency
		applyHeaderOverrides = account.ApplyHeaderOverrides
		if account.ProxyID != nil {
			if account.Proxy == nil || account.Proxy.ID != *account.ProxyID {
				return 0, fmt.Errorf("quota probe source account proxy is unavailable")
			}
			proxyURL = account.Proxy.URL()
		}
		if s.accountTestService.tlsFPProfileService != nil {
			tlsProfile = s.accountTestService.tlsFPProfileService.ResolveTLSProfile(account)
		}
	}
	body, err := fetchUpstreamUsageProbeResponse(ctx, upstreamUsageProbeRequest{
		transport:            s.accountTestService.httpUpstream,
		probeURL:             probeURL,
		apiKey:               credentials.apiKey,
		proxyURL:             proxyURL,
		accountID:            accountID,
		concurrency:          concurrency,
		profile:              profile,
		tlsProfile:           tlsProfile,
		applyHeaderOverrides: applyHeaderOverrides,
	})
	if err != nil {
		return 0, err
	}
	if availability := parseUpstreamUsageAvailability(body); availability != nil {
		return remainingQuotaFromAvailability(availability)
	}
	return parseQuotaPoolProbeResponse(body)
}

func (s *QuotaPoolService) resolveProbeCredentials(ctx context.Context, pool *QuotaPool) (quotaPoolProbeCredentials, error) {
	if pool.CredentialSource == QuotaPoolCredentialSourceAccount {
		if pool.SourceAccountID == nil || s.accountRepo == nil {
			return quotaPoolProbeCredentials{}, fmt.Errorf("quota pool source account is unavailable")
		}
		account, loadErr := s.accountRepo.GetByID(ctx, *pool.SourceAccountID)
		if loadErr != nil {
			return quotaPoolProbeCredentials{}, loadErr
		}
		baseURL := account.GetCredential("base_url")
		apiKey := account.GetCredential("api_key")
		if baseURL == "" || apiKey == "" {
			return quotaPoolProbeCredentials{}, fmt.Errorf("source account must provide base_url and api_key")
		}
		return quotaPoolProbeCredentials{baseURL: baseURL, apiKey: apiKey, account: account}, nil
	}
	if pool.ProbeBaseURL == nil || strings.TrimSpace(*pool.ProbeBaseURL) == "" || pool.ProbeAPIKeyEncrypted == "" {
		return quotaPoolProbeCredentials{}, fmt.Errorf("standalone probe endpoint and key are required")
	}
	if s.encryptor == nil {
		return quotaPoolProbeCredentials{}, fmt.Errorf("quota pool decryptor is unavailable")
	}
	plain, decryptErr := s.encryptor.Decrypt(pool.ProbeAPIKeyEncrypted)
	if decryptErr != nil {
		return quotaPoolProbeCredentials{}, fmt.Errorf("decrypt quota pool probe key: %w", decryptErr)
	}
	return quotaPoolProbeCredentials{baseURL: *pool.ProbeBaseURL, apiKey: plain}, nil
}

func remainingQuotaFromAvailability(availability map[string]any) (float64, error) {
	remaining, ok := firstNumber(availability, "remaining")
	if !ok || remaining < 0 {
		return 0, fmt.Errorf("quota probe response has no valid remaining quota")
	}
	return remaining, nil
}

func parseQuotaPoolProbeResponse(body []byte) (float64, error) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return 0, fmt.Errorf("invalid quota probe JSON: %w", err)
	}
	if nested, ok := payload["data"].(map[string]any); ok {
		payload = nested
	}
	remaining, ok := remainingQuotaFromData(payload)
	if !ok || remaining < 0 {
		return 0, fmt.Errorf("quota probe response has no valid remaining quota")
	}
	return remaining, nil
}

func remainingQuotaFromData(data map[string]any) (float64, bool) {
	remaining, ok := firstNumber(data, "remaining", "remaining_quota", "remaining_usd", "credits_remaining", "balance")
	if ok {
		return remaining, true
	}
	availability, ok := data["availability"].(map[string]any)
	if !ok {
		return 0, false
	}
	return firstNumber(availability, "remaining", "remaining_quota", "remaining_usd", "credits_remaining", "balance")
}

func (s *QuotaPoolService) IncrementUsage(ctx context.Context, poolID int64, amount float64) (*QuotaPoolUsageState, error) {
	if amount <= 0 {
		return nil, fmt.Errorf("quota usage amount must be positive")
	}
	return s.repo.IncrementUsage(ctx, poolID, amount)
}

func (s *QuotaPoolService) encryptProbeKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", nil
	}
	if s.encryptor == nil {
		return "", fmt.Errorf("quota pool encryptor is unavailable")
	}
	value, err := s.encryptor.Encrypt(key)
	if err != nil {
		return "", fmt.Errorf("encrypt quota pool probe key: %w", err)
	}
	return value, nil
}

func normalizeOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func validateQuotaPoolInput(name, platform, credentialSource, quotaSource string, total float64) error {
	if strings.TrimSpace(name) == "" || strings.TrimSpace(platform) == "" {
		return fmt.Errorf("quota pool name and platform are required")
	}
	if credentialSource != QuotaPoolCredentialSourceAccount && credentialSource != QuotaPoolCredentialSourceStandalone {
		return fmt.Errorf("invalid credential_source")
	}
	if quotaSource != QuotaPoolSourceManual && quotaSource != QuotaPoolSourceAuto {
		return fmt.Errorf("invalid quota_source")
	}
	if total < 0 {
		return fmt.Errorf("quota limit cannot be negative")
	}
	return nil
}

func (s *QuotaPoolService) validateProbeConfiguration(
	ctx context.Context,
	platform string,
	credentialSource string,
	sourceAccountID *int64,
	probeBaseURL *string,
	probeCredential string,
	quotaSource string,
) error {
	if quotaSource == QuotaPoolSourceManual {
		return nil
	}
	if credentialSource == QuotaPoolCredentialSourceAccount {
		if sourceAccountID == nil {
			return fmt.Errorf("source_account_id is required for automatic account probe")
		}
		if s.accountRepo == nil {
			return fmt.Errorf("account repository is unavailable")
		}
		account, err := s.accountRepo.GetByID(ctx, *sourceAccountID)
		if err != nil {
			return err
		}
		if account.Platform != platform {
			return fmt.Errorf("source account platform must match quota pool platform")
		}
		if !account.IsAPIKeyOrBedrock() {
			return fmt.Errorf("source account must be an API key or Bedrock account")
		}
		if strings.TrimSpace(account.GetCredential("base_url")) == "" || strings.TrimSpace(account.GetCredential("api_key")) == "" {
			return fmt.Errorf("source account must provide base_url and api_key")
		}
		return nil
	}
	if normalizeOptionalString(probeBaseURL) == nil {
		return fmt.Errorf("probe_base_url is required for automatic standalone probe")
	}
	if strings.TrimSpace(probeCredential) == "" {
		return fmt.Errorf("probe_api_key is required for automatic standalone probe")
	}
	return nil
}

// IsExhausted reports whether the current persisted snapshot blocks new usage.
// Automatic snapshots are enforced only while fresh; stale probes fail open.
func (p *QuotaPool) IsExhausted(now time.Time) bool {
	if p == nil || !p.Enabled {
		return true
	}
	if p.QuotaSource == QuotaPoolSourceManual {
		return p.TotalLimit > 0 && p.TotalUsed >= p.TotalLimit
	}
	return p.ProbeStatus == "ok" && p.FreshUntil != nil && now.Before(*p.FreshUntil) && p.RemainingQuota <= 0
}
