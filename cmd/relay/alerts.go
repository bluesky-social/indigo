package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/bluesky-social/indigo/cmd/relay/relay"
	"github.com/bluesky-social/indigo/cmd/relay/relay/models"
	"github.com/bluesky-social/indigo/util/cliutil"

	"github.com/labstack/echo/v4"
)

const accountLimitAlertHostsPerMessage = 50
const accountLimitAlertMaxTextChars = 2800

type AccountLimitAlertKind string

const (
	AccountLimitAlertKindWarning  = AccountLimitAlertKind("warning")
	AccountLimitAlertKindRecovery = AccountLimitAlertKind("recovery")
)

type AlertMessage struct {
	Cards []quotaAlertCard
}

type quotaAlertCard struct {
	Usage          relay.HostAccountLimitUsage
	Threshold      float64
	Environment    string
	Link           string
	Recovered      bool
	Recommendation quotaRecommendation
}

type Alerter interface {
	SendAlert(ctx context.Context, msg AlertMessage) error
}

type accountLimitAlertClaimer interface {
	ClaimDueAccountLimitAlerts(ctx context.Context, threshold float64, repeatInterval time.Duration, limit int) (*relay.HostAccountLimitAlertClaims, error)
	RecordHostAccountLimitAlertSent(ctx context.Context, hostname string, state models.HostAccountLimitAlertState, sentAt time.Time) error
}

type AccountLimitAlertSentState struct {
	Kind         AccountLimitAlertKind `json:"kind"`
	HostID       uint64                `json:"hostID"`
	Hostname     string                `json:"hostname"`
	AccountCount int64                 `json:"accountCount"`
	AccountLimit int64                 `json:"accountLimit"`
	Usage        float64               `json:"usage"`
	SentAt       time.Time             `json:"sentAt"`
}

func accountLimitAlertSentState(kind AccountLimitAlertKind, usage relay.HostAccountLimitUsage, sentAt time.Time) AccountLimitAlertSentState {
	return AccountLimitAlertSentState{
		Kind:         kind,
		HostID:       usage.ID,
		Hostname:     usage.Hostname,
		AccountCount: usage.AccountCount,
		AccountLimit: usage.AccountLimit,
		Usage:        usage.Usage,
		SentAt:       sentAt,
	}
}

func (s *AccountLimitAlertSentState) normalize(now time.Time) error {
	switch s.Kind {
	case AccountLimitAlertKindWarning, AccountLimitAlertKindRecovery:
	default:
		return fmt.Errorf("invalid account limit alert kind: %s", s.Kind)
	}
	if s.HostID == 0 {
		return fmt.Errorf("account limit alert host ID is required")
	}
	hostname, _, err := relay.ParseHostname(s.Hostname)
	if err != nil {
		return fmt.Errorf("invalid account limit alert hostname: %w", err)
	}
	s.Hostname = hostname
	if s.SentAt.IsZero() {
		s.SentAt = now
	}
	if s.AccountLimit < 0 {
		return fmt.Errorf("account limit alert account limit must not be negative")
	}
	if s.AccountCount < 0 {
		return fmt.Errorf("account limit alert account count must not be negative")
	}
	if s.Usage < 0 {
		return fmt.Errorf("account limit alert usage must not be negative")
	}
	return nil
}

type AccountLimitAlertMonitorConfig struct {
	Threshold       float64
	CheckInterval   time.Duration
	CheckJitter     time.Duration
	RepeatInterval  time.Duration
	Environment     string
	DashboardURL    string
	HostsPerMessage int
	SentCallback    func(context.Context, AccountLimitAlertSentState)
	Recommend       func(context.Context, relay.HostAccountLimitUsage) quotaRecommendation
}

func DefaultAccountLimitAlertMonitorConfig() AccountLimitAlertMonitorConfig {
	return AccountLimitAlertMonitorConfig{
		Threshold:       0.80,
		CheckInterval:   5 * time.Minute,
		CheckJitter:     time.Minute,
		RepeatInterval:  6 * time.Hour,
		HostsPerMessage: accountLimitAlertHostsPerMessage,
	}
}

func (c AccountLimitAlertMonitorConfig) Validate() error {
	if c.Threshold <= 0 || c.Threshold > 1 {
		return fmt.Errorf("account limit alert threshold must be greater than 0 and less than or equal to 1")
	}
	if c.CheckInterval <= 0 {
		return fmt.Errorf("account limit alert interval must be positive")
	}
	if c.CheckJitter < 0 {
		return fmt.Errorf("account limit alert jitter must not be negative")
	}
	if c.RepeatInterval <= 0 {
		return fmt.Errorf("account limit alert repeat interval must be positive")
	}
	if c.HostsPerMessage <= 0 {
		return fmt.Errorf("account limit alert hosts per message must be positive")
	}
	if strings.TrimSpace(c.DashboardURL) != "" {
		u, err := url.Parse(c.DashboardURL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("account limit alert dashboard URL must be an absolute http or https URL")
		}
	}
	return nil
}

type AccountLimitAlertMonitor struct {
	logger  *slog.Logger
	claimer accountLimitAlertClaimer
	alerter Alerter
	config  AccountLimitAlertMonitorConfig

	now func() time.Time
}

func NewAccountLimitAlertMonitor(logger *slog.Logger, claimer accountLimitAlertClaimer, alerter Alerter, config AccountLimitAlertMonitorConfig) (*AccountLimitAlertMonitor, error) {
	if claimer == nil {
		return nil, fmt.Errorf("account limit alert claimer is required")
	}
	if alerter == nil {
		return nil, fmt.Errorf("account limit alerter is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	if err := config.Validate(); err != nil {
		return nil, err
	}
	return &AccountLimitAlertMonitor{
		logger:  logger.With("system", "account-limit-alerts"),
		claimer: claimer,
		alerter: alerter,
		config:  config,
		now:     time.Now,
	}, nil
}

func (m *AccountLimitAlertMonitor) Run(ctx context.Context) {
	delay := initialCheckDelay(m.config.CheckJitter, rand.Int63n)
	for {
		if !waitForAlertCheck(ctx, delay) {
			return
		}
		if err := m.Check(ctx); err != nil {
			m.logger.Error("account limit alert check failed", "err", err)
		}
		delay = jitteredCheckInterval(m.config.CheckInterval, m.config.CheckJitter, rand.Int63n)
	}
}

func waitForAlertCheck(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func initialCheckDelay(jitter time.Duration, randInt63n func(int64) int64) time.Duration {
	if jitter <= 0 {
		return 0
	}
	if randInt63n == nil {
		randInt63n = rand.Int63n
	}
	return time.Duration(randInt63n(int64(jitter) + 1))
}

func jitteredCheckInterval(interval, jitter time.Duration, randInt63n func(int64) int64) time.Duration {
	if jitter <= 0 {
		return interval
	}
	if randInt63n == nil {
		randInt63n = rand.Int63n
	}

	offset := time.Duration(randInt63n(int64(jitter)*2+1)) - jitter
	delay := interval + offset
	if delay < time.Second {
		return time.Second
	}
	return delay
}

func (m *AccountLimitAlertMonitor) Check(ctx context.Context) error {
	claims, err := m.claimer.ClaimDueAccountLimitAlerts(ctx, m.config.Threshold, m.config.RepeatInterval, 0)
	if err != nil {
		return err
	}

	for _, usage := range claims.Recoveries {
		if err := m.alerter.SendAlert(ctx, formatAccountLimitRecoveryAlert(m.config, usage)); err != nil {
			return err
		}
		m.forwardAccountLimitAlertSent(ctx, accountLimitAlertSentState(AccountLimitAlertKindRecovery, usage, usage.AlertSentAt))
	}

	hostsPerMessage := min(m.config.HostsPerMessage, accountLimitAlertHostsPerMessage)
	for offset := 0; offset < len(claims.Warnings); offset += hostsPerMessage {
		end := min(offset+hostsPerMessage, len(claims.Warnings))
		msg := formatAccountLimitAlert(m.config, claims.Warnings[offset:end])
		m.addRecommendations(ctx, msg.Cards)
		for _, batch := range slackQuotaCardBatches(msg.Cards) {
			if err := m.alerter.SendAlert(ctx, AlertMessage{Cards: batch}); err != nil {
				return err
			}
			for _, card := range batch {
				usage := card.Usage
				m.forwardAccountLimitAlertSent(ctx, accountLimitAlertSentState(AccountLimitAlertKindWarning, usage, usage.AlertSentAt))
			}
		}
	}
	return nil
}

func (m *AccountLimitAlertMonitor) addRecommendations(ctx context.Context, cards []quotaAlertCard) {
	if m.config.Recommend == nil {
		return
	}
	// Missing signals should not delay quota notifications indefinitely.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	workers := min(4, len(cards))
	var wg sync.WaitGroup
	for offset := range workers {
		wg.Go(func() {
			for i := offset; i < len(cards) && ctx.Err() == nil; i += workers {
				cards[i].Recommendation = m.config.Recommend(ctx, cards[i].Usage)
			}
		})
	}
	wg.Wait()
}

func slackQuotaCardBatches(cards []quotaAlertCard) [][]quotaAlertCard {
	var batches [][]quotaAlertCard
	var start, size int
	for i, card := range cards {
		length := utf8.RuneCountInString(slackQuotaCardText(card))
		if i > start && size+2+length > accountLimitAlertMaxTextChars {
			batches = append(batches, cards[start:i])
			start, size = i, 0
		}
		if i > start {
			size += 2 // Cards are separated by a blank line in fallback text.
		}
		size += length
	}
	if start < len(cards) {
		batches = append(batches, cards[start:])
	}
	return batches
}

func (m *AccountLimitAlertMonitor) forwardAccountLimitAlertSent(ctx context.Context, state AccountLimitAlertSentState) {
	if m.config.SentCallback != nil {
		m.config.SentCallback(ctx, state)
	}
}

func (s *Service) handleAdminRecordAccountLimitAlertSent(c echo.Context) error {
	var body AccountLimitAlertSentState
	if err := c.Bind(&body); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("invalid body: %s", err))
	}
	if err := body.normalize(time.Now().UTC()); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	state := models.HostAccountLimitAlertStateWarning
	if body.Kind == AccountLimitAlertKindRecovery {
		state = models.HostAccountLimitAlertStateOK
	}
	if err := s.relay.RecordHostAccountLimitAlertSent(c.Request().Context(), body.Hostname, state, body.SentAt); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return c.JSON(http.StatusOK, map[string]any{"success": "true"})
}

func hostReviewURL(dashboardURL, hostname string) string {
	u, err := url.Parse(strings.TrimSpace(dashboardURL))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/dash"
	}
	u.Fragment = ""
	return u.JoinPath("pds", url.PathEscape(hostname)).String()
}

func formatAccountLimitRecoveryAlert(config AccountLimitAlertMonitorConfig, usage relay.HostAccountLimitUsage) AlertMessage {
	return AlertMessage{Cards: []quotaAlertCard{{
		Usage: usage, Threshold: config.Threshold, Environment: strings.TrimSpace(config.Environment),
		Link: hostReviewURL(config.DashboardURL, usage.Hostname), Recovered: true,
	}}}
}

func formatAccountLimitAlert(config AccountLimitAlertMonitorConfig, usages []relay.HostAccountLimitUsage) AlertMessage {
	cards := make([]quotaAlertCard, 0, len(usages))
	for _, usage := range usages {
		cards = append(cards, quotaAlertCard{
			Usage: usage, Threshold: config.Threshold, Environment: strings.TrimSpace(config.Environment),
			Link: hostReviewURL(config.DashboardURL, usage.Hostname), Recommendation: unavailableRecommendation(),
		})
	}
	return AlertMessage{Cards: cards}
}

type SlackAlerter struct {
	client   *http.Client
	endpoint string
	token    string
	channel  string
}

type slackText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type slackBlock struct {
	Type string    `json:"type"`
	Text slackText `json:"text"`
}

func NewSlackAlerter(token, channel string) (*SlackAlerter, error) {
	token = strings.TrimSpace(token)
	channel = strings.TrimSpace(channel)
	if token == "" {
		return nil, fmt.Errorf("slack alert token is required")
	}
	if channel == "" {
		return nil, fmt.Errorf("slack alert channel is required")
	}
	client := cliutil.NewHttpClient()
	client.Timeout = 10 * time.Second
	return &SlackAlerter{
		client:   client,
		endpoint: "https://slack.com/api/chat.postMessage",
		token:    token,
		channel:  channel,
	}, nil
}

func (s *SlackAlerter) SendAlert(ctx context.Context, msg AlertMessage) error {
	blocks := make([]slackBlock, 0, len(msg.Cards))
	fallback := make([]string, 0, len(msg.Cards))
	for _, card := range msg.Cards {
		body := slackQuotaCardText(card)
		fallback = append(fallback, body)
		blocks = append(blocks, slackBlock{Type: "section", Text: slackText{Type: "mrkdwn", Text: body}})
	}
	// With top-level blocks Slack uses text for notifications and screen readers only.
	payload := struct {
		Channel     string       `json:"channel"`
		Text        string       `json:"text"`
		Blocks      []slackBlock `json:"blocks"`
		UnfurlLinks bool         `json:"unfurl_links"`
		UnfurlMedia bool         `json:"unfurl_media"`
	}{
		Channel: s.channel,
		Text:    strings.Join(fallback, "\n\n"),
		Blocks:  blocks,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Content-Type", "application/json")

	client := s.client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("slack alert request failed with status %d: %s", resp.StatusCode, string(respBody))
	}

	var slackResp struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(respBody, &slackResp); err != nil {
		return fmt.Errorf("decoding slack alert response: %w", err)
	}
	if !slackResp.OK {
		if slackResp.Error == "" {
			slackResp.Error = "unknown error"
		}
		return fmt.Errorf("slack alert request failed: %s", slackResp.Error)
	}
	return nil
}

func slackQuotaCardText(card quotaAlertCard) string {
	escape := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	name := escape.Replace(card.Usage.Hostname)
	if card.Environment != "" {
		name += " (" + escape.Replace(card.Environment) + ")"
	}
	label := "PDS repo limit warning"
	if card.Recovered {
		label = "PDS repo limit recovered"
	}
	text := fmt.Sprintf("*%s: %s*\n*Quota:* %d / %d accounts (%.1f%% used) · *Alert threshold:* %.1f%%",
		label, name, card.Usage.AccountCount, card.Usage.AccountLimit, card.Usage.Usage*100, card.Threshold*100)
	if card.Recovered {
		text += "\n*Recovered:* Usage is below the alert threshold."
	} else {
		recommendation := card.Recommendation
		if len(recommendation.Reasons) == 0 {
			recommendation = unavailableRecommendation()
		}
		text += fmt.Sprintf("\n*Recommendation:* %s. %s", recommendation.Action, escape.Replace(recommendation.Reasons[0]))
	}
	if card.Link != "" {
		text += fmt.Sprintf("\n<%s|Review host>", escape.Replace(card.Link))
	}
	return text
}
