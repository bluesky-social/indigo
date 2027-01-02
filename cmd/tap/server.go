package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/bluesky-social/indigo/atproto/auth"
	"github.com/bluesky-social/indigo/atproto/identity"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/bluesky-social/indigo/cmd/tap/models"
	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type TapServer struct {
	db            *gorm.DB
	echo          *echo.Echo
	logger        *slog.Logger
	outbox        *Outbox
	adminPassword string
	idDir         identity.Directory
	firehose      *FirehoseProcessor
	crawler       *Crawler
}

func NewTapServer(logger *slog.Logger, db *gorm.DB, outbox *Outbox, idDir identity.Directory, firehose *FirehoseProcessor, crawler *Crawler, config *TapConfig) *TapServer {
	return &TapServer{
		logger:        logger.With("component", "server"),
		db:            db,
		outbox:        outbox,
		adminPassword: config.AdminPassword,
		idDir:         idDir,
		firehose:      firehose,
		crawler:       crawler,
	}
}

func (ts *TapServer) Start(address string) error {
	ts.echo = echo.New()
	ts.echo.HideBanner = true
	ts.echo.HidePort = true // silence http server started on [::]:port log line
	ts.echo.Use(middleware.LoggerWithConfig(middleware.DefaultLoggerConfig))

	// Apply admin auth middleware if configured
	if ts.adminPassword != "" {
		ts.echo.Use(echo.WrapMiddleware(func(next http.Handler) http.Handler {
			return auth.AdminAuthMiddleware(next.ServeHTTP, []string{ts.adminPassword})
		}))
	}

	ts.echo.GET("/health", ts.handleHealthcheck)
	ts.echo.GET("/channel", ts.handleChannelWebsocket)
	ts.echo.POST("/repos/add", ts.handleAddRepos)
	ts.echo.POST("/repos/remove", ts.handleRemoveRepos)
	ts.echo.GET("/repos/list", ts.handleListRepos)
	ts.echo.GET("/resolve/:did", ts.handleResolveDID)
	ts.echo.GET("/info/:did", ts.handleInfoRepo)
	ts.echo.GET("/stats/repo-count", ts.handleStatsRepoCount)
	ts.echo.GET("/stats/record-count", ts.handleStatsRecordCount)
	ts.echo.GET("/stats/outbox-buffer", ts.handleStatsOutboxBuffer)
	ts.echo.GET("/stats/resync-buffer", ts.handleStatsResyncBuffer)
	ts.echo.GET("/stats/cursors", ts.handleStatsCursors)
	return ts.echo.Start(address)
}

// Shutdown gracefully shuts down the HTTP server.
func (ts *TapServer) Shutdown(ctx context.Context) error {
	return ts.echo.Shutdown(ctx)
}

func (ts *TapServer) handleHealthcheck(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{
		"status": "ok",
	})
}

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

func (ts *TapServer) handleChannelWebsocket(c echo.Context) error {
	if ts.outbox.mode == OutboxModeWebhook {
		return echo.NewHTTPError(http.StatusBadRequest, "websocket not available in webhook mode")
	}

	ws, err := wsUpgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		return err
	}
	defer ws.Close()

	ts.logger.Info("websocket connected")

	// read loop to detect disconnects and handle acks in websocket-ack mode
	disconnected := make(chan struct{})

	go func() {
		for {
			var msg WsResponse
			if err := ws.ReadJSON(&msg); err != nil {
				close(disconnected)
				return
			}

			if ts.outbox.mode == OutboxModeWebsocketAck && msg.Type == WsResponseAck {
				go ts.outbox.AckEvent(msg.ID)
			}
		}
	}()

	for {
		select {
		case <-disconnected:
			ts.logger.Info("websocket disconnected")
			return nil
		case msg, ok := <-ts.outbox.outgoing:
			if !ok {
				return nil
			}
			if err := ws.WriteMessage(websocket.TextMessage, msg.Event); err != nil {
				ts.logger.Info("websocket write error", "error", err)
				return nil
			}
			// In fire-and-forget mode, ack immediately after write succeeds
			// In websocket-ack mode, wait for client to send ack and handle in read loop
			if ts.outbox.mode == OutboxModeFireAndForget {
				go ts.outbox.AckEvent(msg.ID)
			}
		}
	}
}

type DidPayload struct {
	DIDs []string `json:"dids"`
}

func (ts *TapServer) handleAddRepos(c echo.Context) error {
	ctx := c.Request().Context()

	var payload DidPayload
	if err := c.Bind(&payload); err != nil {
		return err
	}

	dids := make([]models.Repo, len(payload.DIDs))
	for i, did := range payload.DIDs {
		dids[i] = models.Repo{
			Did:   did,
			State: models.RepoStatePending,
		}
	}

	if err := ts.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&dids).Error; err != nil {
		ts.logger.Error("failed to insert dids", "error", err)
		return echo.NewHTTPError(http.StatusInternalServerError)
	}

	ts.logger.Info("added dids", "count", len(payload.DIDs))

	return c.NoContent(http.StatusOK)
}

func (ts *TapServer) handleRemoveRepos(c echo.Context) error {
	ctx := c.Request().Context()

	var payload DidPayload
	if err := c.Bind(&payload); err != nil {
		return err
	}

	for _, did := range payload.DIDs {
		err := deleteRepo(ts.db.WithContext(ctx), did)
		if err != nil {
			ts.logger.Error("failed to delete repo", "error", err)
			return echo.NewHTTPError(http.StatusInternalServerError)
		}
	}

	ts.logger.Info("removed dids", "count", len(payload.DIDs))

	return c.NoContent(http.StatusOK)
}

func (ts *TapServer) handleResolveDID(c echo.Context) error {
	didParam := c.Param("did")

	did, err := syntax.ParseDID(didParam)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "improperly formatted DID")
	}

	ident, err := ts.idDir.LookupDID(c.Request().Context(), did)
	if err != nil {
		if err == identity.ErrDIDNotFound {
			return echo.NewHTTPError(http.StatusNotFound, "DID not found")
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to resolve DID")
	}

	return c.JSON(http.StatusOK, ident.DIDDocument())
}

func (ts *TapServer) handleInfoRepo(c echo.Context) error {
	ctx := c.Request().Context()
	did := c.Param("did")

	var repo models.Repo
	if err := ts.db.WithContext(ctx).First(&repo, "did = ?", did).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return echo.NewHTTPError(http.StatusNotFound, "repo not found")
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to get repo")
	}

	var recordCount int64
	ts.db.WithContext(ctx).Model(&models.RepoRecord{}).Where("did = ?", did).Count(&recordCount)

	return c.JSON(http.StatusOK, map[string]any{
		"did":     repo.Did,
		"handle":  repo.Handle,
		"state":   repo.State,
		"rev":     repo.Rev,
		"error":   repo.ErrorMsg,
		"retries": repo.RetryCount,
		"records": recordCount,
	})
}

const (
	listReposDefaultLimit = 500
	listReposMaxLimit     = 1000
)

type ListReposEntry struct {
	Did     string           `json:"did"`
	Handle  string           `json:"handle"`
	State   models.RepoState `json:"state"`
	Rev     string           `json:"rev"`
	Error   string           `json:"error"`
	Retries int              `json:"retries"`
}

type ListReposResp struct {
	Repos  []ListReposEntry `json:"repos"`
	Cursor string           `json:"cursor,omitempty"`
}

// handleListRepos pages through all tracked repos, ordered by DID. The cursor
// returned with a full page is the last DID on that page; it is omitted once
// there are no more repos to return.
func (ts *TapServer) handleListRepos(c echo.Context) error {
	ctx := c.Request().Context()

	limit := listReposDefaultLimit
	if limitParam := c.QueryParam("limit"); limitParam != "" {
		l, err := strconv.Atoi(limitParam)
		if err != nil || l < 1 || l > listReposMaxLimit {
			return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("limit must be an integer between 1 and %d", listReposMaxLimit))
		}
		limit = l
	}

	query := ts.db.WithContext(ctx).Order("did ASC").Limit(limit)
	if cursor := c.QueryParam("cursor"); cursor != "" {
		query = query.Where("did > ?", cursor)
	}

	var repos []models.Repo
	if err := query.Find(&repos).Error; err != nil {
		ts.logger.Error("failed to list repos", "error", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list repos")
	}

	resp := ListReposResp{
		Repos: make([]ListReposEntry, len(repos)),
	}
	for i, repo := range repos {
		resp.Repos[i] = ListReposEntry{
			Did:     repo.Did,
			Handle:  repo.Handle,
			State:   repo.State,
			Rev:     repo.Rev,
			Error:   repo.ErrorMsg,
			Retries: repo.RetryCount,
		}
	}
	if len(repos) == limit {
		resp.Cursor = repos[len(repos)-1].Did
	}

	return c.JSON(http.StatusOK, resp)
}

func (ts *TapServer) handleStatsRepoCount(c echo.Context) error {
	ctx := c.Request().Context()
	var count int64
	if err := ts.db.WithContext(ctx).Model(&models.Repo{}).Count(&count).Error; err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to get repo count")
	}
	return c.JSON(http.StatusOK, map[string]int64{"repo_count": count})
}

func (ts *TapServer) handleStatsRecordCount(c echo.Context) error {
	ctx := c.Request().Context()
	var count int64
	if err := ts.db.WithContext(ctx).Model(&models.RepoRecord{}).Count(&count).Error; err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to get record count")
	}
	return c.JSON(http.StatusOK, map[string]int64{"record_count": count})
}

func (ts *TapServer) handleStatsOutboxBuffer(c echo.Context) error {
	ctx := c.Request().Context()
	var count int64
	if err := ts.db.WithContext(ctx).Model(&models.OutboxBuffer{}).Count(&count).Error; err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to get outbox buffer size")
	}
	return c.JSON(http.StatusOK, map[string]int64{"outbox_buffer": count})
}

func (ts *TapServer) handleStatsResyncBuffer(c echo.Context) error {
	ctx := c.Request().Context()
	var count int64
	if err := ts.db.WithContext(ctx).Model(&models.ResyncBuffer{}).Count(&count).Error; err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to get resync buffer size")
	}
	return c.JSON(http.StatusOK, map[string]int64{"resync_buffer": count})
}

type CursorsResp struct {
	Firehose  *int64  `json:"firehose,omitempty"`
	ListRepos *string `json:"list_repos,omitempty"`
}

func (ts *TapServer) handleStatsCursors(c echo.Context) error {
	ctx := c.Request().Context()
	resp := CursorsResp{}

	if ts.firehose != nil {
		seq := ts.firehose.lastSeq.Load()
		resp.Firehose = &seq
	}

	// Get enumeration cursor based on crawler config
	if ts.crawler != nil {
		cursor, err := ts.crawler.GetCursor(ctx)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to get list repos cursor")
		}
		resp.ListRepos = &cursor
	}

	return c.JSON(http.StatusOK, resp)
}
