package api

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

type WSHub struct {
	redis *redis.Client
}

type wsSubscribeRequest struct {
	Type    string           `json:"type"`
	BotIDs  []string         `json:"bot_ids"`
	LastSeq map[string]int64 `json:"last_seq"`
}

type wsEventEnvelope struct {
	Type     string `json:"type"`
	BotID    string `json:"bot_id"`
	EventID  string `json:"event_id"`
	EventSeq int64  `json:"event_seq"`
	TS       string `json:"ts"`
	Data     any    `json:"data"`
}

type streamMessage struct {
	BotID   uuid.UUID
	Message redis.XMessage
}

func NewWSHub(client *redis.Client) *WSHub {
	return &WSHub{redis: client}
}

func (h *WSHub) Serve(ctx context.Context, conn *websocket.Conn) error {
	var req wsSubscribeRequest
	if err := wsjson.Read(ctx, conn, &req); err != nil {
		return err
	}
	botIDs := make([]uuid.UUID, 0, len(req.BotIDs))
	for _, rawID := range req.BotIDs {
		parsed, err := uuid.Parse(rawID)
		if err != nil {
			return err
		}
		botIDs = append(botIDs, parsed)
	}
	if req.LastSeq == nil {
		req.LastSeq = map[string]int64{}
	}

	lastSentSeq := make(map[uuid.UUID]int64, len(botIDs))
	lastStreamIDs := make(map[uuid.UUID]string, len(botIDs))
	for _, botID := range botIDs {
		lastSentSeq[botID] = req.LastSeq[botID.String()]
		entries, err := h.redis.XRange(ctx, wsStreamKey(botID), "-", "+").Result()
		if err != nil {
			return err
		}
		for _, entry := range entries {
			lastStreamIDs[botID] = entry.ID
			envelope, seq, err := decodeStreamEntry(botID, entry)
			if err != nil {
				return err
			}
			if seq <= lastSentSeq[botID] {
				continue
			}
			lastSentSeq[botID] = seq
			if err := wsjson.Write(ctx, conn, envelope); err != nil {
				return err
			}
		}
		if lastStreamIDs[botID] == "" {
			lastStreamIDs[botID] = "0"
		}
	}

	liveCh := make(chan streamMessage, 32)
	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	for _, botID := range botIDs {
		go h.consumeStream(childCtx, botID, lastStreamIDs[botID], liveCh)
	}

	for {
		select {
		case <-childCtx.Done():
			return childCtx.Err()
		case live := <-liveCh:
			envelope, seq, err := decodeStreamEntry(live.BotID, live.Message)
			if err != nil {
				return err
			}
			if seq <= lastSentSeq[live.BotID] {
				continue
			}
			lastSentSeq[live.BotID] = seq
			if err := wsjson.Write(ctx, conn, envelope); err != nil {
				return err
			}
		}
	}
}

func (h *WSHub) consumeStream(ctx context.Context, botID uuid.UUID, startID string, out chan<- streamMessage) {
	lastID := startID
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		streams, err := h.redis.XRead(ctx, &redis.XReadArgs{Streams: []string{wsStreamKey(botID), lastID}, Block: 500 * time.Millisecond, Count: 100}).Result()
		if err != nil {
			if err == redis.Nil || ctx.Err() != nil {
				continue
			}
			return
		}
		for _, stream := range streams {
			for _, message := range stream.Messages {
				lastID = message.ID
				select {
				case out <- streamMessage{BotID: botID, Message: message}:
				case <-ctx.Done():
					return
				}
			}
		}
	}
}

func decodeStreamEntry(botID uuid.UUID, message redis.XMessage) (wsEventEnvelope, int64, error) {
	seq, err := toInt64(message.Values["event_seq"])
	if err != nil {
		return wsEventEnvelope{}, 0, err
	}
	payload, _ := message.Values["payload"].(string)
	var data any
	if unmarshalErr := json.Unmarshal([]byte(payload), &data); unmarshalErr != nil {
		data = payload
	}
	return wsEventEnvelope{
		Type:     toString(message.Values["type"]),
		BotID:    botID.String(),
		EventID:  toString(message.Values["event_id"]),
		EventSeq: seq,
		TS:       toString(message.Values["ts"]),
		Data:     data,
	}, seq, nil
}

func wsStreamKey(botID uuid.UUID) string {
	return "hub:bot-events:" + botID.String()
}

func toString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	default:
		return ""
	}
}

func toInt64(value any) (int64, error) {
	switch typed := value.(type) {
	case int64:
		return typed, nil
	case int:
		return int64(typed), nil
	case string:
		return strconv.ParseInt(typed, 10, 64)
	default:
		return 0, strconv.ErrSyntax
	}
}
