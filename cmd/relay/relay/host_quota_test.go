package relay

import (
	"context"
	"testing"
	"time"

	"github.com/bluesky-social/indigo/cmd/relay/relay/models"
	"github.com/stretchr/testify/require"
)

func TestHostQuotaHistory(t *testing.T) {
	ctx := context.Background()
	r, db := testRelayWithHostDB(t)
	require.NoError(t, r.MigrateDatabase())
	host := models.Host{Hostname: "first.example.com", AccountCount: 70, AccountLimit: 100}
	require.NoError(t, db.Create(&host).Error)
	require.NoError(t, db.Create(&models.Host{Hostname: "other.example.com", AccountCount: 42, AccountLimit: 50}).Error)

	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	require.NoError(t, r.SampleHostQuotas(ctx, now.Add(-8*24*time.Hour)))
	require.NoError(t, r.SampleHostQuotas(ctx, now.Add(-time.Hour)))
	require.NoError(t, db.Model(&host).Updates(map[string]any{"account_count": 85, "account_limit": 150}).Error)
	require.NoError(t, r.SampleHostQuotas(ctx, now))
	require.NoError(t, db.Model(&host).Update("account_count", 95).Error)
	require.NoError(t, r.SampleHostQuotas(ctx, now.Add(time.Minute)))

	history, err := r.HostQuotaHistory(ctx, host.ID)
	require.NoError(t, err)
	require.Len(t, history, 2)
	require.Equal(t, []models.HostQuotaSample{
		{HostID: host.ID, SampledAt: now.Add(-time.Hour), ObservedAt: new(now.Add(-time.Hour)), AccountCount: 70, AccountLimit: 100},
		{HostID: host.ID, SampledAt: now, ObservedAt: &now, AccountCount: 85, AccountLimit: 150},
	}, history)

	require.NoError(t, db.Model(&host).Update("account_limit", 0).Error)
	require.NoError(t, r.SampleHostQuotas(ctx, now.Add(time.Hour+10*time.Minute)))
	history, err = r.HostQuotaHistory(ctx, host.ID)
	require.NoError(t, err)
	require.Len(t, history, 3)
	require.EqualValues(t, 0, history[2].AccountLimit)
	require.Equal(t, now.Add(time.Hour), history[2].SampledAt)
	require.NotNil(t, history[2].ObservedAt)
	require.Equal(t, now.Add(time.Hour+10*time.Minute), *history[2].ObservedAt)
}
