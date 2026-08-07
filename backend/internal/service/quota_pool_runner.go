package service

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

const (
	quotaPoolProbeInterval      = 10 * time.Minute
	quotaPoolProbeLeaderLockKey = "upstream:quota-pool:probe:leader"
	quotaPoolProbeLeaderLockTTL = time.Hour
	quotaPoolProbePageSize      = 200
)

func (s *QuotaPoolService) SetLeaderLock(lockCache LeaderLockCache, db *sql.DB) {
	if s == nil {
		return
	}
	s.lockCache = lockCache
	s.db = db
}

func (s *QuotaPoolService) Start() {
	if s == nil || s.parentCtx == nil {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.runAutomaticRefreshCycle(s.parentCtx)
		ticker := time.NewTicker(quotaPoolProbeInterval)
		defer ticker.Stop()
		for {
			select {
			case <-s.parentCtx.Done():
				return
			case <-ticker.C:
				s.runAutomaticRefreshCycle(s.parentCtx)
			}
		}
	}()
}

func (s *QuotaPoolService) Stop() {
	if s == nil || s.parentCancel == nil {
		return
	}
	s.parentCancel()
	s.wg.Wait()
}

func (s *QuotaPoolService) runAutomaticRefreshCycle(ctx context.Context) {
	if s == nil || s.repo == nil {
		return
	}
	s.cycleMu.Lock()
	defer s.cycleMu.Unlock()

	release, acquired := tryAcquireSingletonLeaderLock(
		ctx,
		s.lockCache,
		s.db,
		quotaPoolProbeLeaderLockKey,
		s.instanceID,
		quotaPoolProbeLeaderLockTTL,
	)
	if !acquired {
		return
	}
	defer release()

	s.refreshAutomaticPools(ctx)
}

func (s *QuotaPoolService) refreshAutomaticPools(ctx context.Context) {
	for page := 1; ; page++ {
		items, total, err := s.repo.List(ctx, "", "", page, quotaPoolProbePageSize)
		if err != nil {
			logger.LegacyPrintf("service.quota_pool", "list automatic quota pools failed: %v", err)
			return
		}
		for _, pool := range items {
			if pool == nil || !pool.Enabled || pool.QuotaSource != QuotaPoolSourceAuto {
				continue
			}
			if _, err := s.Probe(ctx, pool.ID); err != nil {
				logger.LegacyPrintf("service.quota_pool", "probe quota pool failed: pool=%d err=%v", pool.ID, err)
			}
		}
		if page*quotaPoolProbePageSize >= total || len(items) == 0 {
			return
		}
	}
}
