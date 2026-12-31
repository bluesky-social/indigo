package main

import (
	"testing"

	"github.com/bluesky-social/indigo/cmd/relay/relay"
	"github.com/bluesky-social/indigo/cmd/relay/relay/models"
	"github.com/stretchr/testify/require"
)

func TestRecommendHostQuota(t *testing.T) {
	required := inviteCodeInfo{InviteCodeRequired: new(true), InviteCodeCheckStatus: "reported"}
	open := inviteCodeInfo{InviteCodeRequired: new(false), InviteCodeCheckStatus: "reported"}
	clear := &relay.HostAccountStatusSnapshot{AccountRows: 100}
	flagged := &relay.HostAccountStatusSnapshot{AccountRows: 100, Upstream: map[models.AccountStatus]int64{models.AccountStatusSuspended: 1}}
	full := models.Host{AccountCount: 100, AccountLimit: 100}
	for _, tc := range []struct {
		name   string
		host   models.Host
		status *relay.HostAccountStatusSnapshot
		invite inviteCodeInfo
		action string
		reason string
	}{
		{"blocked", models.Host{Status: models.HostStatusBanned}, nil, inviteCodeInfo{}, "Hold", "blocked"},
		{"missing evidence", full, nil, required, "Investigate", "snapshot is unavailable"},
		{"upstream flags", full, flagged, required, "Investigate", "1 marked suspended"},
		{"unknown invites", full, clear, inviteCodeInfo{}, "Investigate", "invite-code requirement is unavailable"},
		{"headroom", models.Host{AccountCount: 85, AccountLimit: 100}, clear, required, "Hold", "headroom"},
		{"invites not required", full, clear, open, "Hold", "invite codes are not required"},
		{"positive quota pressure", full, clear, required, "Consider increase", "at or over the limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := recommendHostQuota(&tc.host, tc.status, tc.invite)
			require.Equal(t, tc.action, got.Action)
			require.NotEmpty(t, got.Reasons)
			require.Contains(t, got.Reasons[0], tc.reason)
		})
	}
}
