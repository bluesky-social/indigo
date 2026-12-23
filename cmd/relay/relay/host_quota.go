package relay

import (
	"context"
	"fmt"
	"time"

	"github.com/bluesky-social/indigo/cmd/relay/relay/models"
	"gorm.io/gorm"
)

const (
	// HostQuotaSampleInterval is the width of one quota history bucket.
	HostQuotaSampleInterval = time.Hour
	quotaHistoryRetention   = 7 * 24 * time.Hour
)

// SampleHostQuotas stores one snapshot per host per hour and prunes expired snapshots.
func (r *Relay) SampleHostQuotas(ctx context.Context, now time.Time) error {
	observedAt := now.UTC()
	bucket := observedAt.Truncate(HostQuotaSampleInterval)
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO host_quota_sample (host_id, sampled_at, observed_at, account_count, account_limit)
			SELECT id, ?, ?, account_count, account_limit FROM host WHERE account_limit >= 0
			ON CONFLICT (host_id, sampled_at) DO NOTHING`, bucket, observedAt).Error; err != nil {
			return fmt.Errorf("sample host quotas: %w", err)
		}
		if err := tx.Where("sampled_at <= ?", bucket.Add(-quotaHistoryRetention)).Delete(&models.HostQuotaSample{}).Error; err != nil {
			return fmt.Errorf("prune host quota samples: %w", err)
		}
		return nil
	})
}

// HostQuotaHistory returns the retained samples for one host in chronological order.
func (r *Relay) HostQuotaHistory(ctx context.Context, hostID uint64) ([]models.HostQuotaSample, error) {
	samples := make([]models.HostQuotaSample, 0)
	if err := r.db.WithContext(ctx).Where("host_id = ?", hostID).Order("sampled_at ASC").Find(&samples).Error; err != nil {
		return nil, fmt.Errorf("fetch host quota history: %w", err)
	}
	return samples, nil
}
