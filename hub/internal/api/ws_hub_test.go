//go:build integration

package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"

	"github.com/freqtrade/hub/internal/control/auth"
	"github.com/freqtrade/hub/internal/control/rbac"
	"github.com/freqtrade/hub/internal/events"
	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/httpx"
	"github.com/freqtrade/hub/internal/platform/redisx"
	"github.com/redis/go-redis/v9"
)

func TestWSHub_NewClientReceivesLiveEvents(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newWSRedis(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	publisher := events.NewPublisher(client, clock)
	botID := uuid.Must(uuid.NewRandom())

	server := newWSTestServer(client)
	defer server.Close()
	conn := dialWS(t, server.URL)
	defer conn.Close(websocket.StatusNormalClosure, "")
	writeSubscribe(t, conn, map[string]any{"type": "subscribe", "bot_ids": []string{botID.String()}})

	if _, _, err := publisher.Publish(ctx, events.Event{BotID: botID, Type: "entry", Payload: []byte(`{"trade_id":1}`), TS: clock.Now()}); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	message := readEnvelope(t, conn)
	if message.EventSeq != 1 {
		t.Fatalf("event_seq = %d, want 1", message.EventSeq)
	}
}

func TestWSHub_LastSeqReplays(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newWSRedis(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	publisher := events.NewPublisher(client, clock)
	botID := uuid.Must(uuid.NewRandom())

	for i := 0; i < 3; i++ {
		if _, _, err := publisher.Publish(ctx, events.Event{BotID: botID, Type: "entry", Payload: []byte(`{"trade_id":1}`), TS: clock.Now()}); err != nil {
			t.Fatalf("Publish(%d) error = %v", i, err)
		}
	}

	server := newWSTestServer(client)
	defer server.Close()
	conn := dialWS(t, server.URL)
	defer conn.Close(websocket.StatusNormalClosure, "")
	writeSubscribe(t, conn, map[string]any{"type": "subscribe", "bot_ids": []string{botID.String()}, "last_seq": map[string]any{botID.String(): 1}})

	message2 := readEnvelope(t, conn)
	message3 := readEnvelope(t, conn)
	if message2.EventSeq != 2 || message3.EventSeq != 3 {
		t.Fatalf("event seqs = %d,%d want 2,3", message2.EventSeq, message3.EventSeq)
	}
}

func TestWSHub_Dedup_SameSeqNotSentTwice(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newWSRedis(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	publisher := events.NewPublisher(client, clock)
	botID := uuid.Must(uuid.NewRandom())

	if _, _, err := publisher.Publish(ctx, events.Event{BotID: botID, Type: "entry", Payload: []byte(`{"trade_id":1}`), TS: clock.Now()}); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	server := newWSTestServer(client)
	defer server.Close()
	conn := dialWS(t, server.URL)
	defer conn.Close(websocket.StatusNormalClosure, "")
	writeSubscribe(t, conn, map[string]any{"type": "subscribe", "bot_ids": []string{botID.String()}, "last_seq": map[string]any{botID.String(): 0}})

	message := readEnvelope(t, conn)
	if message.EventSeq != 1 {
		t.Fatalf("event_seq = %d, want 1", message.EventSeq)
	}

	if err := client.XAdd(ctx, &redis.XAddArgs{Stream: wsStreamKey(botID), Values: map[string]any{"event_id": uuid.Must(uuid.NewRandom()).String(), "event_seq": 1, "type": "entry", "ts": clock.Now().UTC().Format(time.RFC3339), "payload": `{"trade_id":1}`}}).Err(); err != nil {
		t.Fatalf("XAdd(duplicate) error = %v", err)
	}

	readCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	var duplicate wsEnvelope
	err := wsjson.Read(readCtx, conn, &duplicate)
	if err == nil {
		t.Fatalf("received duplicate message: %+v", duplicate)
	}
}

func TestWSHub_OnlySubscribedBotIDs(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newWSRedis(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	publisher := events.NewPublisher(client, clock)
	botA := uuid.Must(uuid.NewRandom())
	botB := uuid.Must(uuid.NewRandom())

	server := newWSTestServer(client)
	defer server.Close()
	conn := dialWS(t, server.URL)
	defer conn.Close(websocket.StatusNormalClosure, "")
	writeSubscribe(t, conn, map[string]any{"type": "subscribe", "bot_ids": []string{botA.String()}})

	if _, _, err := publisher.Publish(ctx, events.Event{BotID: botB, Type: "entry", Payload: []byte(`{"trade_id":1}`), TS: clock.Now()}); err != nil {
		t.Fatalf("Publish(botB) error = %v", err)
	}

	readCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	var message wsEnvelope
	err := wsjson.Read(readCtx, conn, &message)
	if err == nil {
		t.Fatalf("unexpected message for unsubscribed bot: %+v", message)
	}
}

type wsEnvelope struct {
	Type     string         `json:"type"`
	BotID    string         `json:"bot_id"`
	EventID  string         `json:"event_id"`
	EventSeq int64          `json:"event_seq"`
	TS       string         `json:"ts"`
	Data     map[string]any `json:"data"`
}

func newWSTestServer(client *redis.Client) *httptest.Server {
	hub := NewWSHub(client)
	engine := gin.New()
	engine.Use(httpx.RequestIDMiddleware())
	group := engine.Group("/api/hub/v1")
	group.Use(auth.JWT(testJWTSecret), rbac.RequireRole(rbac.RoleViewer))
	RegisterWSRoutes(group, hub)
	return httptest.NewServer(engine)
}

func dialWS(t *testing.T, baseURL string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + "/api/hub/v1/ws"
	conn, _, err := websocket.Dial(context.Background(), wsURL, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": []string{"Bearer " + makeViewerJWT(t)}}})
	if err != nil {
		t.Fatalf("websocket.Dial() error = %v", err)
	}
	return conn
}

func writeSubscribe(t *testing.T, conn *websocket.Conn, payload map[string]any) {
	t.Helper()
	if err := wsjson.Write(context.Background(), conn, payload); err != nil {
		t.Fatalf("wsjson.Write() error = %v", err)
	}
}

func readEnvelope(t *testing.T, conn *websocket.Conn) wsEnvelope {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var message wsEnvelope
	if err := wsjson.Read(ctx, conn, &message); err != nil {
		t.Fatalf("wsjson.Read() error = %v", err)
	}
	return message
}

func newWSRedis(t *testing.T) *redis.Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "redis:7.2-alpine",
			ExposedPorts: []string{"6379/tcp"},
			WaitingFor:   wait.ForListeningPort("6379/tcp").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start redis error = %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("container.Host() error = %v", err)
	}
	port, err := container.MappedPort(ctx, "6379/tcp")
	if err != nil {
		t.Fatalf("container.MappedPort() error = %v", err)
	}
	client, err := redisx.Open(ctx, fmt.Sprintf("redis://%s:%s/0", host, port.Port()))
	if err != nil {
		t.Fatalf("redisx.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}
