//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

func TestGatewayMonitoring_EndToEnd_EventArrivesWithin2s(t *testing.T) {
	t.Parallel()
	deps := startStackDeps(t)
	defer deps.cleanup()
	fake := newFakeFreqtrade(t)
	defer fake.server.Close()
	gateway := startGateway(t, deps)
	defer stopGateway(t, gateway)
	botID := registerBot(t, gateway.addr, "bot-a", fake.wsURL())
	fake.waitForConnections(t, 1, 10*time.Second)
	conn := dialGatewayWS(t, gateway.addr)
	defer conn.Close(websocket.StatusNormalClosure, "")
	writeGatewaySubscribe(t, conn, botID)
	fake.broadcast(map[string]any{"type": "entry", "bot_id": botID, "trade_id": 1})
	msg := readGatewayEnvelope(t, conn, 2*time.Second)
	if msg["type"] != "entry" || msg["bot_id"] != botID || int(msg["event_seq"].(float64)) != 1 {
		t.Fatalf("message = %+v", msg)
	}
}

func TestGatewayMonitoring_OwnerFailoverWithin60s(t *testing.T) {
	t.Parallel()
	deps := startStackDeps(t)
	defer deps.cleanup()
	fake := newFakeFreqtrade(t)
	defer fake.server.Close()
	gateway1 := startGateway(t, deps)
	botID := registerBot(t, gateway1.addr, "bot-a", fake.wsURL())
	fake.waitForConnections(t, 1, 10*time.Second)
	time.Sleep(1 * time.Second)
	fake.broadcast(map[string]any{"type": "entry", "bot_id": botID, "trade_id": 1})
	time.Sleep(1 * time.Second)
	oldSeq := 1

	stopGateway(t, gateway1)
	time.Sleep(35 * time.Second)
	gateway2 := startGateway(t, deps)
	defer stopGateway(t, gateway2)
	time.Sleep(5 * time.Second)

	conn := dialGatewayWS(t, gateway2.addr)
	defer conn.Close(websocket.StatusNormalClosure, "")
	writeGatewaySubscribeWithLastSeq(t, conn, botID, oldSeq)
	fake.broadcast(map[string]any{"type": "entry", "bot_id": botID, "trade_id": 2})
	second := readGatewayEnvelope(t, conn, 25*time.Second)
	newSeq := int(second["event_seq"].(float64))
	if newSeq != oldSeq+1 {
		t.Fatalf("oldSeq=%d newSeq=%d", oldSeq, newSeq)
	}
}

type fakeFreqtrade struct {
	server  *httptest.Server
	mu      sync.Mutex
	conns   map[*websocket.Conn]struct{}
	config  map[string]any
	reloads int
}

func newFakeFreqtrade(t *testing.T) *fakeFreqtrade {
	t.Helper()
	f := &fakeFreqtrade{
		conns: map[*websocket.Conn]struct{}{},
		config: map[string]any{
			"runmode": "dry_run",
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/message/ws", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "token" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		f.mu.Lock()
		f.conns[conn] = struct{}{}
		f.mu.Unlock()
		defer func() {
			f.mu.Lock()
			delete(f.conns, conn)
			f.mu.Unlock()
			conn.Close(websocket.StatusNormalClosure, "")
		}()
		for {
			var message map[string]any
			if err := wsjson.Read(r.Context(), conn, &message); err != nil {
				return
			}
		}
	})
	mux.HandleFunc("/api/v1/token/login", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  fakeFreqtradeAccessToken(t),
			"refresh_token": fakeFreqtradeAccessToken(t),
		})
	})
	mux.HandleFunc("/api/v1/token/refresh", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": fakeFreqtradeAccessToken(t),
		})
	})
	mux.HandleFunc("/api/v1/reload_config", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.reloads++
		f.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/api/v1/show_config", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(f.config)
	})
	f.server = httptest.NewServer(mux)
	return f
}

func fakeFreqtradeAccessToken(t *testing.T) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("sign fake freqtrade token error = %v", err)
	}
	return token
}

func (f *fakeFreqtrade) baseURL() string {
	return f.server.URL
}

func (f *fakeFreqtrade) wsURL() string {
	return "ws" + strings.TrimPrefix(f.server.URL, "http")
}

func (f *fakeFreqtrade) broadcast(payload map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for conn := range f.conns {
		_ = wsjson.Write(context.Background(), conn, payload)
	}
}

func (f *fakeFreqtrade) waitForConnections(t *testing.T, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		count := len(f.conns)
		f.mu.Unlock()
		if count >= want {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("upstream ws connections < %d within %s", want, timeout)
}

func (f *fakeFreqtrade) reloadCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reloads
}

func dialGatewayWS(t *testing.T, addr string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.Dial(context.Background(), "ws://"+addr+"/api/hub/v1/ws", &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": []string{"Bearer " + makeGatewayJWT(t)}}})
	if err != nil {
		t.Fatalf("dial ws error = %v", err)
	}
	return conn
}

func writeGatewaySubscribe(t *testing.T, conn *websocket.Conn, botID string) {
	t.Helper()
	if err := wsjson.Write(context.Background(), conn, map[string]any{"type": "subscribe", "bot_ids": []string{botID}}); err != nil {
		t.Fatalf("write subscribe error = %v", err)
	}
}

func writeGatewaySubscribeWithLastSeq(t *testing.T, conn *websocket.Conn, botID string, lastSeq int) {
	t.Helper()
	if err := wsjson.Write(context.Background(), conn, map[string]any{"type": "subscribe", "bot_ids": []string{botID}, "last_seq": map[string]any{botID: lastSeq}}); err != nil {
		t.Fatalf("write subscribe error = %v", err)
	}
}

func readGatewayEnvelope(t *testing.T, conn *websocket.Conn, timeout time.Duration) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var message map[string]any
	if err := wsjson.Read(ctx, conn, &message); err != nil {
		t.Fatalf("read gateway envelope error = %v", err)
	}
	return message
}
