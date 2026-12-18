package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bluesky-social/indigo/cmd/relay/relay"
	"github.com/bluesky-social/indigo/cmd/relay/relay/models"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestHostDetailQuotaAndInviteCheck(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		body     string
		want     string
		required *bool
	}{
		{"required", http.StatusOK, `{"inviteCodeRequired":true}`, "reported", new(true)},
		{"not required", http.StatusOK, `{"inviteCodeRequired":false}`, "reported", new(false)},
		{"not reported", http.StatusOK, `{}`, "not_reported", nil},
		{"oversized description", http.StatusOK, `{"inviteCodeRequired":true,"description":"` + strings.Repeat("a", 64<<10) + `"}`, "unavailable", nil},
		{"unavailable", http.StatusServiceUnavailable, `{"error":"ServiceUnavailable"}`, "unavailable", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pds := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/xrpc/com.atproto.server.describeServer" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				if _, err := w.Write([]byte(tc.body)); err != nil {
					t.Errorf("write response: %v", err)
				}
			}))
			defer pds.Close()
			hostname := strings.TrimPrefix(pds.URL, "https://")
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			require.NoError(t, err)
			r, err := relay.NewRelay(db, nil, nil, relay.DefaultRelayConfig())
			require.NoError(t, err)
			require.NoError(t, db.Create(&models.Host{Hostname: hostname, AccountCount: 85, AccountLimit: 100}).Error)
			require.NoError(t, r.SampleHostQuotas(context.Background(), time.Now()))
			svc, err := NewService(r, nil)
			require.NoError(t, err)
			svc.hostClient.Client = pds.Client()

			req := httptest.NewRequest(http.MethodGet, "/admin/pds/detail?host="+url.QueryEscape(hostname), nil)
			resp := httptest.NewRecorder()
			require.NoError(t, svc.handleHostDetail(echo.New().NewContext(req, resp)))
			require.Equal(t, http.StatusOK, resp.Code)
			var detail hostDetail
			require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &detail))
			require.Equal(t, hostname, detail.Host.Hostname)
			require.Equal(t, int64(85), detail.Host.AccountCount)
			require.Len(t, detail.QuotaHistory, 1)
			require.Equal(t, int64(100), detail.QuotaHistory[0].AccountLimit)
			require.Equal(t, tc.want, detail.InviteCodeCheckStatus)
			require.Equal(t, tc.required, detail.InviteCodeRequired)
			require.EqualValues(t, 50, detail.EventLimits.PerSecond)
			require.EqualValues(t, 2600, detail.EventLimits.PerHour)
			require.EqualValues(t, 21000, detail.EventLimits.PerDay)
			require.False(t, detail.EventLimits.Subscribed)

			inviteReq := httptest.NewRequest(http.MethodGet, "/admin/pds/inviteCodes?host="+url.QueryEscape(hostname), nil)
			inviteResp := httptest.NewRecorder()
			require.NoError(t, svc.handleHostInviteCodes(echo.New().NewContext(inviteReq, inviteResp)))
			require.Equal(t, http.StatusOK, inviteResp.Code)
			var invite inviteCodeInfo
			require.NoError(t, json.Unmarshal(inviteResp.Body.Bytes(), &invite))
			require.Equal(t, tc.want, invite.InviteCodeCheckStatus)
			require.Equal(t, tc.required, invite.InviteCodeRequired)
			require.NotContains(t, inviteResp.Body.String(), "quotaHistory")

			if tc.required != nil && *tc.required {
				// Quota can change while Slack enriches an already-claimed alert.
				require.NoError(t, db.Create(&models.Account{DID: "did:plc:snapshot-test", HostID: detail.Host.ID}).Error)
				got := svc.recommendAlertHost(context.Background(), relay.HostAccountLimitUsage{
					ID: detail.Host.ID, Hostname: hostname, AccountCount: 85, AccountLimit: 85,
				})
				require.Equal(t, "Consider increase", got.Action)
				require.Contains(t, got.Reasons[0], "85 of 85 accounts")
			}
		})
	}
}

func TestHostDetailAccountStatusSnapshot(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	r, err := relay.NewRelay(db, nil, nil, relay.DefaultRelayConfig())
	require.NoError(t, err)
	require.True(t, db.Migrator().HasIndex(&models.Account{}, "idx_account_host_id"))
	svc, err := NewService(r, nil)
	require.NoError(t, err)

	hosts := []models.Host{
		{Hostname: "snapshot.example", NoSSL: true, AccountCount: 85, AccountLimit: 100},
		{Hostname: "elsewhere.example", NoSSL: true},
		{Hostname: "empty.example", NoSSL: true},
	}
	require.NoError(t, db.Create(&hosts).Error)
	accounts := []models.Account{
		{DID: "did:plc:snapshot-active", HostID: hosts[0].ID},
		{DID: "did:plc:snapshot-takedown", HostID: hosts[0].ID, Status: models.AccountStatusTakendown, UpstreamStatus: models.AccountStatusSuspended},
		{DID: "did:plc:snapshot-throttled", HostID: hosts[0].ID, Status: models.AccountStatusHostThrottled, UpstreamStatus: models.AccountStatusTakendown},
		{DID: "did:plc:snapshot-deleted", HostID: hosts[0].ID, Status: models.AccountStatusDeleted, UpstreamStatus: models.AccountStatusDeleted},
		{DID: "did:plc:snapshot-other", HostID: hosts[0].ID, UpstreamStatus: "unrecognized-private-value"},
		{DID: "did:plc:snapshot-elsewhere", HostID: hosts[1].ID, Status: models.AccountStatusTakendown},
	}
	require.NoError(t, db.Create(&accounts).Error)

	getSnapshot := func(hostname string) json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/admin/pds/detail?host="+url.QueryEscape(hostname), nil)
		resp := httptest.NewRecorder()
		require.NoError(t, svc.handleHostDetail(echo.New().NewContext(req, resp)))
		require.Equal(t, http.StatusOK, resp.Code)
		for _, account := range accounts {
			require.NotContains(t, resp.Body.String(), account.DID)
		}
		var detail map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &detail))
		return detail["accountStatus"]
	}
	require.JSONEq(t, `{
		"accountRows": 5,
		"local": {"active": 2, "takendown": 1, "host-throttled": 1, "deleted": 1},
		"upstream": {"active": 1, "suspended": 1, "takendown": 1, "deleted": 1, "other": 1}
	}`, string(getSnapshot(hosts[0].Hostname)))
	require.JSONEq(t, `{"accountRows": 0, "local": {}, "upstream": {}}`, string(getSnapshot(hosts[2].Hostname)))

	require.NoError(t, db.Model(&accounts[0]).Update("host_id", hosts[1].ID).Error)
	require.JSONEq(t, `{
		"accountRows": 4,
		"local": {"active": 1, "takendown": 1, "host-throttled": 1, "deleted": 1},
		"upstream": {"suspended": 1, "takendown": 1, "deleted": 1, "other": 1}
	}`, string(getSnapshot(hosts[0].Hostname)))

	listReq := httptest.NewRequest(http.MethodGet, "/admin/pds/list", nil)
	listResp := httptest.NewRecorder()
	require.NoError(t, svc.handleListHosts(echo.New().NewContext(listReq, listResp)))
	require.Equal(t, http.StatusOK, listResp.Code)
	require.Contains(t, listResp.Body.String(), hosts[0].Hostname)
	require.NotContains(t, listResp.Body.String(), "accountStatus")
}
