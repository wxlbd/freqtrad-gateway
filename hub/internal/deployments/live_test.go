//go:build integration

package deployments

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/freqtrade/hub/internal/backtests"
	"github.com/freqtrade/hub/internal/bots"
	"github.com/freqtrade/hub/internal/control/rbac"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestPublishLive_NotAdmin_Returns403(t *testing.T) {
	t.Parallel()

	deps := newLiveDeps("trade_live")
	handler := NewHandler(NewService(deps))
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware(), injectRole(rbac.RoleOperator))
	router.POST("/api/hub/v1/backtests/:id/publish/live", handler.PublishLive)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests/"+deps.taskID.String()+"/publish/live", bytes.NewBufferString(`{"target_bot_id":"`+deps.bot.ID.String()+`","confirm_phrase":"PUBLISH LIVE"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idem-1")
	router.ServeHTTP(recorder, req)
	if got := recorder.Code; got != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", got, http.StatusForbidden)
	}
}

func TestPublishLive_NoConfirmPhrase_Returns400(t *testing.T) {
	t.Parallel()

	deps := newLiveDeps("trade_live")
	handler := NewHandler(NewService(deps))
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware(), injectRole(rbac.RoleAdmin), injectActor(deps.actorID))
	router.POST("/api/hub/v1/backtests/:id/publish/live", handler.PublishLive)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests/"+deps.taskID.String()+"/publish/live", bytes.NewBufferString(`{"target_bot_id":"`+deps.bot.ID.String()+`","confirm_phrase":"NOPE"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idem-1")
	router.ServeHTTP(recorder, req)
	if got := recorder.Code; got != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", got, http.StatusBadRequest)
	}
}

func TestPublishLive_NoPriorDryRun_Returns409(t *testing.T) {
	t.Parallel()

	deps := newLiveDeps("trade_live")
	handler := NewHandler(NewService(deps))
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware(), injectRole(rbac.RoleAdmin), injectActor(deps.actorID))
	router.POST("/api/hub/v1/backtests/:id/publish/live", handler.PublishLive)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests/"+deps.taskID.String()+"/publish/live", bytes.NewBufferString(`{"target_bot_id":"`+deps.bot.ID.String()+`","confirm_phrase":"PUBLISH LIVE"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idem-1")
	router.ServeHTTP(recorder, req)
	if got := recorder.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}
}

func TestPublishLive_WrongBotMode_Returns409(t *testing.T) {
	t.Parallel()

	deps := newLiveDeps("trade_dry")
	deps.existsDryRun = true
	handler := NewHandler(NewService(deps))
	router := gin.New()
	router.Use(httpx.RequestIDMiddleware(), injectRole(rbac.RoleAdmin), injectActor(deps.actorID))
	router.POST("/api/hub/v1/backtests/:id/publish/live", handler.PublishLive)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/hub/v1/backtests/"+deps.taskID.String()+"/publish/live", bytes.NewBufferString(`{"target_bot_id":"`+deps.bot.ID.String()+`","confirm_phrase":"PUBLISH LIVE"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "idem-1")
	router.ServeHTTP(recorder, req)
	if got := recorder.Code; got != http.StatusConflict {
		t.Fatalf("status = %d, want %d", got, http.StatusConflict)
	}
}

func TestPublishLive_CreatesSeparateDeployment(t *testing.T) {
	t.Parallel()

	deps := newLiveDeps("trade_live")
	deps.existsDryRun = true
	dryRunDep, err := NewService(deps).PublishDryRun(nil, deps.taskID, deps.dryBot.ID, deps.actorID, "dry-idem")
	if err != nil {
		t.Fatalf("PublishDryRun() error = %v", err)
	}
	liveDep, err := NewService(deps).PublishLive(nil, deps.taskID, deps.bot.ID, deps.actorID, "live-idem", "PUBLISH LIVE")
	if err != nil {
		t.Fatalf("PublishLive() error = %v", err)
	}
	if liveDep.ID == dryRunDep.ID || liveDep.Mode != "live" {
		t.Fatalf("dry=%+v live=%+v", dryRunDep, liveDep)
	}
}

func TestPublishLive_AuditsAdminActor(t *testing.T) {
	t.Parallel()

	deps := newLiveDeps("trade_live")
	deps.existsDryRun = true
	liveDep, err := NewService(deps).PublishLive(nil, deps.taskID, deps.bot.ID, deps.actorID, "live-idem", "PUBLISH LIVE")
	if err != nil {
		t.Fatalf("PublishLive() error = %v", err)
	}
	if deps.auditCount != 1 || liveDep.CreatedBy != deps.actorID {
		t.Fatalf("audit=%d createdBy=%s actor=%s", deps.auditCount, liveDep.CreatedBy, deps.actorID)
	}
}

type liveDeps struct {
	*fakeDeps
	taskID       uuid.UUID
	bot          *bots.Bot
	dryBot       *bots.Bot
	actorID      uuid.UUID
	existsDryRun bool
}

func newLiveDeps(mode string) *liveDeps {
	taskID := uuid.Must(uuid.NewRandom())
	actorID := uuid.Must(uuid.NewRandom())
	bot := &bots.Bot{ID: uuid.Must(uuid.NewRandom()), Mode: mode}
	dryBot := &bots.Bot{ID: uuid.Must(uuid.NewRandom()), Mode: "trade_dry"}
	fd := &fakeDeps{publishability: &backtests.Publishability{Status: "publishable"}, bot: bot, launchManifestID: uuid.Must(uuid.NewRandom()), driftStatus: "no_drift"}
	return &liveDeps{fakeDeps: fd, taskID: taskID, bot: bot, dryBot: dryBot, actorID: actorID}
}

func (l *liveDeps) GetBot(botID uuid.UUID) *bots.Bot {
	if botID == l.bot.ID {
		return l.bot
	}
	if botID == l.dryBot.ID {
		return l.dryBot
	}
	return nil
}

func (l *liveDeps) ExistsDryRun(taskID uuid.UUID) bool { return l.existsDryRun && taskID == l.taskID }

func injectRole(role rbac.Role) gin.HandlerFunc {
	return func(c *gin.Context) { c.Set(rbac.ContextKeyRole, role); c.Next() }
}

func injectActor(actorID uuid.UUID) gin.HandlerFunc {
	return func(c *gin.Context) { c.Set("actor_id", actorID.String()); c.Next() }
}
