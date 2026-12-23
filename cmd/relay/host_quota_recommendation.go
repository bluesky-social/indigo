package main

import (
	"context"
	"fmt"

	"github.com/bluesky-social/indigo/cmd/relay/relay"
	"github.com/bluesky-social/indigo/cmd/relay/relay/models"
)

type quotaRecommendation struct {
	Action  string   `json:"action"`
	Reasons []string `json:"reasons"`
}

func recommendHostQuota(host *models.Host, snapshot *relay.HostAccountStatusSnapshot, invite inviteCodeInfo) quotaRecommendation {
	if host.Status == models.HostStatusBanned {
		return quotaRecommendation{"Hold", []string{"The host is blocked by this relay."}}
	}
	var reasons []string
	switch {
	case snapshot == nil:
		reasons = append(reasons, "The account status snapshot is unavailable.")
	case snapshot.AccountRows == 0:
		reasons = append(reasons, "This relay has no account rows for this host to review.")
	default:
		for _, group := range []struct {
			label  string
			counts map[models.AccountStatus]int64
		}{{"Relay-local", snapshot.Local}, {"Last recorded upstream", snapshot.Upstream}} {
			if n := group.counts[models.AccountStatusSuspended]; n > 0 {
				reasons = append(reasons, fmt.Sprintf("%s status: %d marked suspended.", group.label, n))
			}
			if n := group.counts[models.AccountStatusTakendown]; n > 0 {
				reasons = append(reasons, fmt.Sprintf("%s status: %d marked taken down.", group.label, n))
			}
		}
		if snapshot.Local["other"] > 0 || snapshot.Upstream["other"] > 0 {
			reasons = append(reasons, "The account snapshot includes unclassified statuses in the Other bucket.")
		}
	}
	if invite.InviteCodeCheckStatus == "not_reported" {
		reasons = append(reasons, "The host did not report whether invite codes are required.")
	} else if invite.InviteCodeCheckStatus != "reported" || invite.InviteCodeRequired == nil {
		reasons = append(reasons, "The host's invite-code requirement is unavailable.")
	}
	if len(reasons) > 0 {
		return quotaRecommendation{"Investigate", reasons}
	}
	usage := fmt.Sprintf("%d of %d accounts", host.AccountCount, host.AccountLimit)
	switch {
	case host.AccountLimit <= 0:
		return quotaRecommendation{"Hold", []string{"There is no positive account limit to assess quota pressure."}}
	case host.AccountCount < host.AccountLimit:
		return quotaRecommendation{"Hold", []string{fmt.Sprintf("Current quota still has headroom (%s).", usage)}}
	case !*invite.InviteCodeRequired:
		return quotaRecommendation{"Hold", []string{fmt.Sprintf("Quota is at or over the limit (%s), but the host reports that invite codes are not required.", usage)}}
	default:
		return quotaRecommendation{"Consider increase", []string{
			fmt.Sprintf("Current quota is at or over the limit (%s).", usage),
			"The host reports that it requires invite codes.",
			"The relay-local and last recorded upstream statuses show no recorded suspensions or takedowns.",
		}}
	}
}

func (s *Service) recommendAlertHost(ctx context.Context, usage relay.HostAccountLimitUsage) quotaRecommendation {
	host, err := s.relay.GetHostByID(ctx, usage.ID)
	if err != nil {
		return unavailableRecommendation()
	}
	status, err := s.relay.HostAccountStatuses(ctx, host.ID)
	if err != nil {
		return unavailableRecommendation()
	}
	// Keep the evidence for quota pressure tied to the numbers in the card.
	host.AccountCount = usage.AccountCount
	host.AccountLimit = usage.AccountLimit
	return recommendHostQuota(host, &status, s.hostInviteCodes(ctx, host))
}

func unavailableRecommendation() quotaRecommendation {
	return quotaRecommendation{"Investigate", []string{"Review signals are unavailable; open host details."}}
}
