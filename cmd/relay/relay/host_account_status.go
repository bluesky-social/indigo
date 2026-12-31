package relay

import (
	"context"
	"fmt"
	"time"

	"github.com/bluesky-social/indigo/cmd/relay/relay/models"
)

// HostAccountStatusSnapshot counts each stored account once in each breakdown,
// including rows that do not count toward host quota.
type HostAccountStatusSnapshot struct {
	AccountRows int64                          `json:"accountRows"`
	Local       map[models.AccountStatus]int64 `json:"local"`
	Upstream    map[models.AccountStatus]int64 `json:"upstream"`
}

// HostAccountStatuses returns separate local and upstream counts from one database snapshot.
func (r *Relay) HostAccountStatuses(ctx context.Context, hostID uint64) (HostAccountStatusSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var groups []struct {
		LocalBucket    models.AccountStatus
		UpstreamBucket models.AccountStatus
		Count          int64
	}
	statuses := []models.AccountStatus{
		models.AccountStatusActive, models.AccountStatusDeactivated, models.AccountStatusDeleted,
		models.AccountStatusDesynchronized, models.AccountStatusSuspended, models.AccountStatusTakendown,
		models.AccountStatusThrottled, models.AccountStatusHostThrottled, models.AccountStatusInactive,
	}
	// Bucket unknown upstream values before grouping so result size does not grow with raw status values.
	if err := r.db.WithContext(ctx).Model(&models.Account{}).
		Select(`CASE WHEN status IN ? THEN status ELSE 'other' END AS local_bucket,
			CASE WHEN upstream_status IN ? THEN upstream_status ELSE 'other' END AS upstream_bucket,
			COUNT(*) AS count`, statuses, statuses).
		Where("host_id = ?", hostID).Group("local_bucket, upstream_bucket").Scan(&groups).Error; err != nil {
		return HostAccountStatusSnapshot{}, fmt.Errorf("count host account statuses: %w", err)
	}
	snapshot := HostAccountStatusSnapshot{
		Local:    make(map[models.AccountStatus]int64),
		Upstream: make(map[models.AccountStatus]int64),
	}
	for _, group := range groups {
		snapshot.AccountRows += group.Count
		snapshot.Local[group.LocalBucket] += group.Count
		snapshot.Upstream[group.UpstreamBucket] += group.Count
	}
	return snapshot, nil
}
