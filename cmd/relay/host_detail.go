package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/bluesky-social/indigo/cmd/relay/relay"
	"github.com/bluesky-social/indigo/cmd/relay/relay/models"
	"github.com/labstack/echo/v4"
)

type inviteCodeInfo struct {
	InviteCodeRequired    *bool      `json:"inviteCodeRequired"`
	InviteCodeCheckStatus string     `json:"inviteCodeCheckStatus"`
	InviteCodeCheckedAt   *time.Time `json:"inviteCodeCheckedAt,omitempty"`
}

type hostEventLimits struct {
	PerSecond  int64 `json:"perSecond"`
	PerHour    int64 `json:"perHour"`
	PerDay     int64 `json:"perDay"`
	Subscribed bool  `json:"subscribed"`
}

type hostDetail struct {
	Host           *models.Host                    `json:"host"`
	QuotaHistory   []models.HostQuotaSample        `json:"quotaHistory"`
	EventLimits    hostEventLimits                 `json:"eventLimits"`
	AccountStatus  relay.HostAccountStatusSnapshot `json:"accountStatus"`
	Recommendation quotaRecommendation             `json:"recommendation"`
	inviteCodeInfo
}

func (s *Service) getAdminHost(c echo.Context) (*models.Host, error) {
	name := c.QueryParam("host")
	if name == "" {
		return nil, echo.NewHTTPError(http.StatusBadRequest, "host is required")
	}
	host, err := s.relay.GetHost(c.Request().Context(), name)
	if errors.Is(err, relay.ErrHostNotFound) {
		return nil, echo.NewHTTPError(http.StatusNotFound, "PDS host not found on this relay")
	}
	return host, err
}

func (s *Service) hostInviteCodes(ctx context.Context, host *models.Host) inviteCodeInfo {
	// Use the registered hostname and the public-only client for the PDS lookup.
	if host.NoSSL {
		return inviteCodeInfo{InviteCodeCheckStatus: "unavailable"}
	}
	required, err := s.hostClient.InviteCodeRequired(ctx, "https://"+host.Hostname)
	if err != nil {
		return inviteCodeInfo{InviteCodeCheckStatus: "unavailable"}
	}
	checkedAt := time.Now().UTC()
	status := "reported"
	if required == nil {
		status = "not_reported"
	}
	return inviteCodeInfo{required, status, &checkedAt}
}

func (s *Service) handleHostInviteCodes(c echo.Context) error {
	host, err := s.getAdminHost(c)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, s.hostInviteCodes(c.Request().Context(), host))
}

func (s *Service) handleHostDetail(c echo.Context) error {
	ctx := c.Request().Context()
	host, err := s.getAdminHost(c)
	if err != nil {
		return err
	}
	history, err := s.relay.HostQuotaHistory(ctx, host.ID)
	if err != nil {
		return err
	}
	accountStatus, err := s.relay.HostAccountStatuses(ctx, host.ID)
	if err != nil {
		return err
	}
	// Disconnected hosts still have configured limits for their next subscription.
	counts, err := s.relay.Slurper.GetLimits(host.Hostname)
	subscribed := err == nil
	if !subscribed {
		computed := s.relay.Slurper.ComputeLimiterCounts(host.AccountLimit, host.Trusted)
		counts = &computed
	}
	invites := s.hostInviteCodes(ctx, host)
	return c.JSON(http.StatusOK, hostDetail{
		Host:           host,
		QuotaHistory:   history,
		AccountStatus:  accountStatus,
		EventLimits:    hostEventLimits{counts.PerSecond, counts.PerHour, counts.PerDay, subscribed},
		Recommendation: recommendHostQuota(host, &accountStatus, invites),
		inviteCodeInfo: invites,
	})
}

func (s *Service) sampleHostQuotas(ctx context.Context) {
	for ctx.Err() == nil {
		now := time.Now().UTC()
		next := now.Truncate(relay.HostQuotaSampleInterval).Add(relay.HostQuotaSampleInterval)
		sampleCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := s.relay.SampleHostQuotas(sampleCtx, now)
		cancel()
		if err != nil && ctx.Err() == nil {
			s.logger.Warn("failed to sample host quotas", "err", err)
		}
		if !waitForAlertCheck(ctx, time.Until(next)) {
			return
		}
	}
}
