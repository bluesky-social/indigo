package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/bluesky-social/indigo/cmd/tap/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthcheck(t *testing.T) {
	te := newTestEnv(t, testEnvOpts{
		outboxMode: OutboxModeFireAndForget,
	})

	resp, err := http.Get(te.baseURL() + "/health")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var body map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, "ok", body["status"])
}

func TestAddAndRemoveRepos(t *testing.T) {
	te := newTestEnv(t, testEnvOpts{
		outboxMode: OutboxModeFireAndForget,
	})

	dids := []string{"did:example:repo1", "did:example:repo2", "did:example:repo3"}

	// Add repos
	payload := fmt.Sprintf(`{"dids":["%s","%s","%s"]}`, dids[0], dids[1], dids[2])
	resp, err := http.Post(te.baseURL()+"/repos/add", "application/json", strings.NewReader(payload))
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// Verify repos exist in DB
	var count int64
	te.db.Model(&models.Repo{}).Count(&count)
	assert.Equal(t, int64(3), count)

	// Remove one repo
	removePayload := fmt.Sprintf(`{"dids":["%s"]}`, dids[0])
	resp2, err := http.Post(te.baseURL()+"/repos/remove", "application/json", strings.NewReader(removePayload))
	require.NoError(t, err)
	resp2.Body.Close()
	assert.Equal(t, http.StatusOK, resp2.StatusCode)

	// Verify count decreased
	te.db.Model(&models.Repo{}).Count(&count)
	assert.Equal(t, int64(2), count)
}

func TestStatsRepoCount(t *testing.T) {
	te := newTestEnv(t, testEnvOpts{
		outboxMode: OutboxModeFireAndForget,
	})

	// Insert repos directly
	te.db.Create(&models.Repo{Did: "did:example:stats1", State: models.RepoStateActive})
	te.db.Create(&models.Repo{Did: "did:example:stats2", State: models.RepoStatePending})

	resp, err := http.Get(te.baseURL() + "/stats/repo-count")
	require.NoError(t, err)
	defer resp.Body.Close()

	var body map[string]int64
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, int64(2), body["repo_count"])
}

func TestStatsRecordCount(t *testing.T) {
	te := newTestEnv(t, testEnvOpts{
		outboxMode: OutboxModeFireAndForget,
	})

	// Insert records directly
	te.db.Create(&models.RepoRecord{Did: "did:example:rec", Collection: "app.bsky.feed.post", Rkey: "1", Cid: "cid1"})
	te.db.Create(&models.RepoRecord{Did: "did:example:rec", Collection: "app.bsky.feed.post", Rkey: "2", Cid: "cid2"})
	te.db.Create(&models.RepoRecord{Did: "did:example:rec", Collection: "app.bsky.feed.like", Rkey: "1", Cid: "cid3"})

	resp, err := http.Get(te.baseURL() + "/stats/record-count")
	require.NoError(t, err)
	defer resp.Body.Close()

	var body map[string]int64
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, int64(3), body["record_count"])
}

func TestStatsOutboxBuffer(t *testing.T) {
	te := newTestEnv(t, testEnvOpts{
		outboxMode: OutboxModeFireAndForget,
	})

	// Push events — they'll be written to the outbox_buffers table
	te.pushRecordEvents("did:example:outbox", 4, false)

	resp, err := http.Get(te.baseURL() + "/stats/outbox-buffer")
	require.NoError(t, err)
	defer resp.Body.Close()

	var body map[string]int64
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, int64(4), body["outbox_buffer"])
}

func TestStatsResyncBuffer(t *testing.T) {
	te := newTestEnv(t, testEnvOpts{
		outboxMode: OutboxModeFireAndForget,
	})

	// Insert resync buffer entries directly
	te.db.Create(&models.ResyncBuffer{Did: "did:example:resync1", Data: `{}`})
	te.db.Create(&models.ResyncBuffer{Did: "did:example:resync2", Data: `{}`})

	resp, err := http.Get(te.baseURL() + "/stats/resync-buffer")
	require.NoError(t, err)
	defer resp.Body.Close()

	var body map[string]int64
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, int64(2), body["resync_buffer"])
}

func listRepos(t *testing.T, te *testEnv, query string) ListReposResp {
	t.Helper()

	resp, err := http.Get(te.baseURL() + "/repos/list" + query)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var body ListReposResp
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	return body
}

func TestListRepos(t *testing.T) {
	te := newTestEnv(t, testEnvOpts{
		outboxMode: OutboxModeFireAndForget,
	})

	// Insert out of order; results should come back sorted by DID
	te.db.Create(&models.Repo{Did: "did:example:list3", State: models.RepoStatePending})
	te.db.Create(&models.Repo{Did: "did:example:list1", State: models.RepoStateActive, Handle: "one.example.com", Rev: "3kb3fge5lm32x"})
	te.db.Create(&models.Repo{Did: "did:example:list5", State: models.RepoStateError, ErrorMsg: "failed to resolve DID", RetryCount: 2})
	te.db.Create(&models.Repo{Did: "did:example:list2", State: models.RepoStateDesynchronized})
	te.db.Create(&models.Repo{Did: "did:example:list4", State: models.RepoStateActive})

	// Default limit returns everything, without a cursor
	body := listRepos(t, te, "")
	require.Len(t, body.Repos, 5)
	assert.Empty(t, body.Cursor)
	assert.Equal(t, ListReposEntry{
		Did:    "did:example:list1",
		Handle: "one.example.com",
		State:  models.RepoStateActive,
		Rev:    "3kb3fge5lm32x",
	}, body.Repos[0])
	assert.Equal(t, ListReposEntry{
		Did:     "did:example:list5",
		State:   models.RepoStateError,
		Error:   "failed to resolve DID",
		Retries: 2,
	}, body.Repos[4])

	// Page through with a small limit, following the cursor
	var dids []string
	cursor := ""
	pages := 0
	for {
		query := "?limit=2"
		if cursor != "" {
			query += "&cursor=" + url.QueryEscape(cursor)
		}
		page := listRepos(t, te, query)
		pages++
		assert.LessOrEqual(t, len(page.Repos), 2)
		for _, repo := range page.Repos {
			dids = append(dids, repo.Did)
		}
		if page.Cursor == "" {
			break
		}
		cursor = page.Cursor
		require.Less(t, pages, 10, "pagination did not terminate")
	}
	assert.Equal(t, 3, pages)
	assert.Equal(t, []string{
		"did:example:list1",
		"did:example:list2",
		"did:example:list3",
		"did:example:list4",
		"did:example:list5",
	}, dids)

	// The maximum limit is accepted
	assert.Len(t, listRepos(t, te, "?limit=1000").Repos, 5)

	// When the page size divides the total evenly, the final full page still
	// returns a cursor, and the following page is empty
	page := listRepos(t, te, "?limit=5")
	assert.Len(t, page.Repos, 5)
	assert.Equal(t, "did:example:list5", page.Cursor)
	page = listRepos(t, te, "?limit=5&cursor="+url.QueryEscape(page.Cursor))
	assert.Empty(t, page.Repos)
	assert.Empty(t, page.Cursor)
}

func TestListReposEmpty(t *testing.T) {
	te := newTestEnv(t, testEnvOpts{
		outboxMode: OutboxModeFireAndForget,
	})

	resp, err := http.Get(te.baseURL() + "/repos/list")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// An empty result should be an empty JSON array, not null
	var body map[string]json.RawMessage
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.JSONEq(t, `[]`, string(body["repos"]))
	assert.NotContains(t, body, "cursor")
}

func TestListReposInvalidLimit(t *testing.T) {
	te := newTestEnv(t, testEnvOpts{
		outboxMode: OutboxModeFireAndForget,
	})

	for _, limit := range []string{"0", "-1", "1001", "abc"} {
		resp, err := http.Get(te.baseURL() + "/repos/list?limit=" + limit)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "limit=%s", limit)
	}
}
