package events

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"

	"github.com/freqtrade/hub/internal/bots"
)

type BotReader interface {
	List(ctx context.Context) ([]*bots.Bot, error)
}

type BotCredentialReader interface {
	GetDecryptedCredentials(ctx context.Context, botID uuid.UUID) (username, password, wsToken string, err error)
}

type UpstreamBridge struct {
	bots      BotReader
	creds     BotCredentialReader
	lease     *Manager
	publisher *Publisher
	mu        sync.Mutex
	running   map[uuid.UUID]context.CancelFunc
}

func NewUpstreamBridge(botReader BotReader, credentialReader BotCredentialReader, lease *Manager, publisher *Publisher) *UpstreamBridge {
	return &UpstreamBridge{
		bots:      botReader,
		creds:     credentialReader,
		lease:     lease,
		publisher: publisher,
		running:   map[uuid.UUID]context.CancelFunc{},
	}
}

func (b *UpstreamBridge) Run(ctx context.Context) error {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		if err := b.sync(ctx); err != nil && ctx.Err() == nil {
			return err
		}
		select {
		case <-ctx.Done():
			b.stopAll()
			return nil
		case <-ticker.C:
		}
	}
}

func (b *UpstreamBridge) sync(ctx context.Context) error {
	items, err := b.bots.List(ctx)
	if err != nil {
		return err
	}
	for _, bot := range items {
		if bot.WSBaseURL == "" {
			continue
		}
		b.ensureRunner(ctx, bot)
	}
	return nil
}

func (b *UpstreamBridge) ensureRunner(ctx context.Context, bot *bots.Bot) {
	b.mu.Lock()
	_, ok := b.running[bot.ID]
	b.mu.Unlock()
	if ok {
		return
	}
	lease, acquired, err := b.lease.Acquire(ctx, bot.ID)
	if err != nil || !acquired {
		return
	}
	runnerCtx, cancel := context.WithCancel(ctx)
	b.mu.Lock()
	b.running[bot.ID] = cancel
	b.mu.Unlock()
	go b.runBot(runnerCtx, bot, lease)
}

func (b *UpstreamBridge) runBot(ctx context.Context, bot *bots.Bot, lease *Lease) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer func() {
		_ = b.lease.Release(context.Background(), lease)
		b.mu.Lock()
		delete(b.running, bot.ID)
		b.mu.Unlock()
	}()
	_, _, wsToken, err := b.creds.GetDecryptedCredentials(ctx, bot.ID)
	if err != nil {
		return
	}
	wsURL, err := resolveUpstreamWSURL(bot.WSBaseURL, wsToken)
	if err != nil {
		return
	}
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	_ = wsjson.Write(ctx, conn, map[string]any{"type": "subscribe", "data": []string{"entry", "exit", "bot_state"}})
	go func() {
		renewTicker := time.NewTicker(10 * time.Second)
		defer renewTicker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-renewTicker.C:
				if err := b.lease.Renew(ctx, lease); err != nil {
					cancel()
					return
				}
			}
		}
	}()
	for {
		if ctx.Err() != nil {
			return
		}
		var payload map[string]any
		err := wsjson.Read(ctx, conn, &payload)
		if err != nil {
			if websocket.CloseStatus(err) >= 0 || ctx.Err() != nil {
				return
			}
			continue
		}
		typ, _ := payload["type"].(string)
		raw, _ := json.Marshal(payload)
		_, _, _ = b.publisher.Publish(ctx, Event{BotID: bot.ID, Type: typ, Payload: raw, TS: time.Now().UTC()})
	}
}

func (b *UpstreamBridge) stopAll() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, cancel := range b.running {
		cancel()
	}
	b.running = map[uuid.UUID]context.CancelFunc{}
}

func resolveUpstreamWSURL(baseURL, wsToken string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "ws" && parsed.Scheme != "wss" {
		return "", fmt.Errorf("unsupported websocket scheme %q", parsed.Scheme)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("websocket host is required")
	}

	path := strings.TrimRight(parsed.Path, "/")
	if path == "" {
		parsed.Path = "/api/v1/message/ws"
	} else if path != "/api/v1/message/ws" {
		parsed.Path = path + "/api/v1/message/ws"
	}

	query := parsed.Query()
	if token := strings.TrimSpace(wsToken); token != "" {
		query.Set("token", token)
	}
	if query.Get("token") == "" {
		return "", fmt.Errorf("websocket token is required")
	}
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}
