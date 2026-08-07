package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/quotapool"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type quotaPoolRepository struct {
	client *dbent.Client
	db     *sql.DB
}

func NewQuotaPoolRepository(client *dbent.Client, db *sql.DB) service.QuotaPoolRepository {
	return &quotaPoolRepository{client: client, db: db}
}

func (r *quotaPoolRepository) Create(ctx context.Context, pool *service.QuotaPool) error {
	builder := r.client.QuotaPool.Create().
		SetName(pool.Name).
		SetPlatform(pool.Platform).
		SetCredentialSource(quotapool.CredentialSource(pool.CredentialSource)).
		SetQuotaSource(quotapool.QuotaSource(pool.QuotaSource)).
		SetTotalLimit(pool.TotalLimit).
		SetTotalUsed(pool.TotalUsed).
		SetRemainingQuota(pool.RemainingQuota).
		SetEnabled(pool.Enabled).
		SetProbeStatus(pool.ProbeStatus)
	if pool.SourceAccountID != nil {
		builder.SetSourceAccountID(*pool.SourceAccountID)
	}
	if pool.ProbeBaseURL != nil {
		builder.SetProbeBaseURL(*pool.ProbeBaseURL)
	}
	if pool.ProbeAPIKeyEncrypted != "" {
		builder.SetProbeAPIKeyEncrypted(pool.ProbeAPIKeyEncrypted)
	}
	created, err := builder.Save(ctx)
	if err != nil {
		return fmt.Errorf("create quota pool: %w", err)
	}
	copyQuotaPool(pool, created)
	return nil
}

func (r *quotaPoolRepository) GetByID(ctx context.Context, id int64) (*service.QuotaPool, error) {
	row, err := r.client.QuotaPool.Get(ctx, id)
	if err != nil {
		if dbent.IsNotFound(err) {
			return nil, service.ErrQuotaPoolNotFound
		}
		return nil, err
	}
	pool := quotaPoolEntityToService(row)
	if err := r.populateAccountCounts(ctx, []*service.QuotaPool{pool}); err != nil {
		return nil, err
	}
	return pool, nil
}

func (r *quotaPoolRepository) Update(ctx context.Context, pool *service.QuotaPool) error {
	accountCount := pool.AccountCount
	updater := r.client.QuotaPool.UpdateOneID(pool.ID).
		SetName(pool.Name).
		SetCredentialSource(quotapool.CredentialSource(pool.CredentialSource)).
		SetQuotaSource(quotapool.QuotaSource(pool.QuotaSource)).
		SetTotalLimit(pool.TotalLimit).
		SetTotalUsed(pool.TotalUsed).
		SetRemainingQuota(pool.RemainingQuota).
		SetProbeStatus(pool.ProbeStatus).
		SetEnabled(pool.Enabled).
		AddVersion(1)
	if pool.LastProbeAt != nil {
		updater.SetLastProbeAt(*pool.LastProbeAt)
	} else {
		updater.ClearLastProbeAt()
	}
	if pool.FreshUntil != nil {
		updater.SetFreshUntil(*pool.FreshUntil)
	} else {
		updater.ClearFreshUntil()
	}
	if pool.LastError != "" {
		updater.SetLastError(pool.LastError)
	} else {
		updater.ClearLastError()
	}
	if pool.SourceAccountID != nil {
		updater.SetSourceAccountID(*pool.SourceAccountID)
	} else {
		updater.ClearSourceAccountID()
	}
	if pool.ProbeBaseURL != nil {
		updater.SetProbeBaseURL(*pool.ProbeBaseURL)
	} else {
		updater.ClearProbeBaseURL()
	}
	if pool.ProbeAPIKeyEncrypted != "" {
		updater.SetProbeAPIKeyEncrypted(pool.ProbeAPIKeyEncrypted)
	}
	updated, err := updater.Save(ctx)
	if err != nil {
		if dbent.IsNotFound(err) {
			return service.ErrQuotaPoolNotFound
		}
		return err
	}
	copyQuotaPool(pool, updated)
	pool.AccountCount = accountCount
	return nil
}

func (r *quotaPoolRepository) Delete(ctx context.Context, id int64) error {
	if r.db == nil {
		if err := r.client.QuotaPool.DeleteOneID(id).Exec(ctx); err != nil {
			if dbent.IsNotFound(err) {
				return service.ErrQuotaPoolNotFound
			}
			return err
		}
		return nil
	}
	result, err := r.db.ExecContext(ctx, `
		DELETE FROM upstream_quota_pools
		WHERE id = $1
		  AND NOT EXISTS (SELECT 1 FROM accounts WHERE quota_pool_id = $1 AND deleted_at IS NULL)
	`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	var exists bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM upstream_quota_pools WHERE id = $1)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return service.ErrQuotaPoolNotFound
	}
	return service.ErrQuotaPoolInUse
}

func (r *quotaPoolRepository) List(ctx context.Context, platform, search string, page, pageSize int) ([]*service.QuotaPool, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	query := r.client.QuotaPool.Query()
	if strings.TrimSpace(platform) != "" {
		query = query.Where(quotapool.PlatformEQ(strings.TrimSpace(platform)))
	}
	if strings.TrimSpace(search) != "" {
		query = query.Where(quotapool.NameContainsFold(strings.TrimSpace(search)))
	}
	total, err := query.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := query.Order(dbent.Desc(quotapool.FieldID)).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	if err != nil {
		return nil, 0, err
	}
	items := make([]*service.QuotaPool, 0, len(rows))
	for _, row := range rows {
		items = append(items, quotaPoolEntityToService(row))
	}
	if err := r.populateAccountCounts(ctx, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *quotaPoolRepository) ListByIDs(ctx context.Context, ids []int64) ([]*service.QuotaPool, error) {
	if len(ids) == 0 {
		return []*service.QuotaPool{}, nil
	}
	rows, err := r.client.QuotaPool.Query().Where(quotapool.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]*service.QuotaPool, 0, len(rows))
	for _, row := range rows {
		items = append(items, quotaPoolEntityToService(row))
	}
	if err := r.populateAccountCounts(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *quotaPoolRepository) SetAccountPool(ctx context.Context, accountID int64, poolID *int64) error {
	var result sql.Result
	var err error
	if poolID == nil {
		result, err = r.db.ExecContext(ctx, `UPDATE accounts SET quota_pool_id = NULL, updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, accountID)
	} else {
		result, err = r.db.ExecContext(ctx, `UPDATE accounts SET quota_pool_id = $1, updated_at = NOW() WHERE id = $2 AND deleted_at IS NULL`, *poolID, accountID)
	}
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return service.ErrAccountNotFound
	}
	if r.db != nil {
		if err := enqueueSchedulerOutbox(ctx, r.db, service.SchedulerOutboxEventAccountChanged, &accountID, nil, nil); err != nil {
			logger.LegacyPrintf("repository.quota_pool", "enqueue account quota pool change failed: account=%d err=%v", accountID, err)
		}
	}
	return nil
}

func (r *quotaPoolRepository) GetAccountPoolID(ctx context.Context, accountID int64) (*int64, error) {
	var value sql.NullInt64
	if err := r.db.QueryRowContext(ctx, `SELECT quota_pool_id FROM accounts WHERE id = $1 AND deleted_at IS NULL`, accountID).Scan(&value); err != nil {
		if err == sql.ErrNoRows {
			return nil, service.ErrAccountNotFound
		}
		return nil, err
	}
	if !value.Valid {
		return nil, nil
	}
	return &value.Int64, nil
}

func (r *quotaPoolRepository) GetGroupQuotaSummary(ctx context.Context, groupID int64) (*service.GroupQuotaSummary, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT a.quota_pool_id, COALESCE(a.extra, '{}'::jsonb)
		FROM accounts a
		JOIN account_groups ag ON ag.account_id = a.id
		WHERE ag.group_id = $1 AND a.deleted_at IS NULL AND a.status = 'active'
	`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	poolIDs := make([]int64, 0)
	seen := make(map[int64]struct{})
	boundAccountCounts := make(map[int64]int)
	unbound := make([]map[string]any, 0)
	accountCount := 0
	for rows.Next() {
		accountCount++
		var poolID sql.NullInt64
		var extraBytes []byte
		if err := rows.Scan(&poolID, &extraBytes); err != nil {
			return nil, err
		}
		if poolID.Valid {
			boundAccountCounts[poolID.Int64]++
			if _, ok := seen[poolID.Int64]; !ok {
				seen[poolID.Int64] = struct{}{}
				poolIDs = append(poolIDs, poolID.Int64)
			}
			continue
		}
		var extra map[string]any
		if len(extraBytes) > 0 {
			_ = json.Unmarshal(extraBytes, &extra)
		}
		unbound = append(unbound, extra)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	pools, err := r.ListByIDs(ctx, poolIDs)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	result := &service.GroupQuotaSummary{
		GroupID: groupID, AccountCount: accountCount,
		CoveredAccountCount: countCoveredUnboundAccounts(unbound),
		PoolCount:           len(poolIDs), UnboundAccountCount: len(unbound),
		QuotaStatus: "ok", UpdatedAt: now,
	}
	for _, pool := range pools {
		result.CoveredAccountCount += boundAccountCounts[pool.ID]
		result.TotalRemaining += poolTotalRemaining(pool, now)
		if pool.QuotaSource == service.QuotaPoolSourceAuto && (pool.ProbeStatus == "failed" || pool.ProbeStatus == "stale" || pool.ProbeStatus == "unknown" || pool.FreshUntil == nil || now.After(*pool.FreshUntil)) {
			result.QuotaStatus = "stale"
		}
	}
	for _, extra := range unbound {
		result.TotalRemaining += extraRemaining(extra, "quota_limit", "quota_used")
	}
	if result.CoveredAccountCount < result.AccountCount {
		result.QuotaStatus = "incomplete"
	}
	return result, nil
}

func (r *quotaPoolRepository) IncrementUsage(ctx context.Context, poolID int64, amount float64) (*service.QuotaPoolUsageState, error) {
	row := r.db.QueryRowContext(ctx, `
		UPDATE upstream_quota_pools
		SET total_used = total_used + $1,
		    remaining_quota = CASE
				WHEN quota_source = 'auto' AND probe_status = 'ok' AND fresh_until > NOW() THEN GREATEST(remaining_quota - $1, 0)
				WHEN quota_source = 'manual' AND total_limit > 0 THEN GREATEST(total_limit - (total_used + $1), 0)
				ELSE remaining_quota
			END,
		    version = version + 1,
		    updated_at = NOW()
		WHERE id = $2 AND enabled = TRUE
		  AND (quota_source <> 'manual' OR total_limit = 0 OR total_used + $1 <= total_limit)
		  AND (quota_source = 'manual' OR probe_status <> 'ok' OR fresh_until IS NULL OR fresh_until <= NOW() OR remaining_quota >= $1)
		RETURNING total_used, total_limit, remaining_quota
	`, amount, poolID)
	state := &service.QuotaPoolUsageState{}
	if err := row.Scan(&state.TotalUsed, &state.TotalLimit, &state.RemainingQuota); err != nil {
		if err == sql.ErrNoRows {
			return nil, service.ErrQuotaPoolExceeded
		}
		return nil, err
	}
	return state, nil
}

func quotaPoolEntityToService(row *dbent.QuotaPool) *service.QuotaPool {
	if row == nil {
		return nil
	}
	return &service.QuotaPool{
		ID: row.ID, Name: row.Name, Platform: row.Platform,
		CredentialSource: string(row.CredentialSource), SourceAccountID: row.SourceAccountID,
		ProbeBaseURL: row.ProbeBaseURL, ProbeAPIKeyEncrypted: derefString(row.ProbeAPIKeyEncrypted),
		HasProbeCredentials: row.ProbeAPIKeyEncrypted != nil && *row.ProbeAPIKeyEncrypted != "",
		QuotaSource:         string(row.QuotaSource), TotalLimit: row.TotalLimit, TotalUsed: row.TotalUsed,
		RemainingQuota: row.RemainingQuota, LastProbeAt: row.LastProbeAt,
		FreshUntil: row.FreshUntil, ProbeStatus: row.ProbeStatus, LastError: derefString(row.LastError),
		Enabled: row.Enabled, Version: row.Version, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func copyQuotaPool(dst *service.QuotaPool, src *dbent.QuotaPool) {
	converted := quotaPoolEntityToService(src)
	*dst = *converted
}

func poolRemaining(limit, used, fallback float64) float64 {
	if limit > 0 {
		return math.Max(0, limit-used)
	}
	return math.Max(0, fallback)
}

func poolTotalRemaining(pool *service.QuotaPool, now time.Time) float64 {
	if pool == nil || !pool.Enabled {
		return 0
	}
	if pool.QuotaSource == service.QuotaPoolSourceManual {
		return poolRemaining(pool.TotalLimit, pool.TotalUsed, 0)
	}
	return math.Max(0, pool.RemainingQuota)
}

func extraRemaining(extra map[string]any, limitKey, usedKey string) float64 {
	limit := extraFloat(extra, limitKey)
	if limit <= 0 {
		return 0
	}
	return math.Max(0, limit-extraFloat(extra, usedKey))
}

func extraHasQuota(extra map[string]any) bool {
	return extraFloat(extra, "quota_limit") > 0
}

func countCoveredUnboundAccounts(accounts []map[string]any) int {
	count := 0
	for _, extra := range accounts {
		if extraHasQuota(extra) {
			count++
		}
	}
	return count
}

func extraFloat(extra map[string]any, key string) float64 {
	value, ok := extra[key]
	if !ok {
		return 0
	}
	switch typed := value.(type) {
	case float64:
		return typed
	case float32:
		return float64(typed)
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case json.Number:
		parsed, _ := typed.Float64()
		return parsed
	case string:
		var parsed float64
		_, _ = fmt.Sscan(strings.TrimSpace(typed), &parsed)
		return parsed
	default:
		return 0
	}
}

func (r *quotaPoolRepository) populateAccountCounts(ctx context.Context, pools []*service.QuotaPool) error {
	if r.db == nil || len(pools) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(pools))
	byID := make(map[int64]*service.QuotaPool, len(pools))
	for _, pool := range pools {
		if pool == nil || pool.ID <= 0 {
			continue
		}
		ids = append(ids, pool.ID)
		byID[pool.ID] = pool
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT quota_pool_id, COUNT(*)
		FROM accounts
		WHERE quota_pool_id = ANY($1) AND deleted_at IS NULL
		GROUP BY quota_pool_id
	`, pq.Array(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var poolID int64
		var count int
		if err := rows.Scan(&poolID, &count); err != nil {
			return err
		}
		if pool := byID[poolID]; pool != nil {
			pool.AccountCount = count
		}
	}
	return rows.Err()
}
