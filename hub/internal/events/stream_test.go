//go:build integration

package events

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
)

func TestStreamPublisher_AssignsMonotonicSeq(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newTestRedis(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	publisher := NewPublisher(client, clock)
	botID := uuid.Must(uuid.NewRandom())

	_, seq1, err := publisher.Publish(ctx, Event{BotID: botID, Type: "entry", Payload: []byte(`{"trade_id":1}`), TS: clock.Now()})
	if err != nil {
		t.Fatalf("Publish(seq1) error = %v", err)
	}
	_, seq2, err := publisher.Publish(ctx, Event{BotID: botID, Type: "entry", Payload: []byte(`{"trade_id":2}`), TS: clock.Now()})
	if err != nil {
		t.Fatalf("Publish(seq2) error = %v", err)
	}
	_, seq3, err := publisher.Publish(ctx, Event{BotID: botID, Type: "entry", Payload: []byte(`{"trade_id":3}`), TS: clock.Now()})
	if err != nil {
		t.Fatalf("Publish(seq3) error = %v", err)
	}

	if seq1 != 1 || seq2 != 2 || seq3 != 3 {
		t.Fatalf("seqs = %d,%d,%d want 1,2,3", seq1, seq2, seq3)
	}
}

func TestStreamPublisher_WritesAllFields(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newTestRedis(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	publisher := NewPublisher(client, clock)
	botID := uuid.Must(uuid.NewRandom())

	_, _, err := publisher.Publish(ctx, Event{BotID: botID, Type: "entry", Payload: []byte(`{"trade_id":1}`), TS: clock.Now()})
	if err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	entries, err := client.XRange(ctx, streamKey(botID), "-", "+").Result()
	if err != nil {
		t.Fatalf("XRange() error = %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(entries) = %d, want 1", len(entries))
	}
	values := entries[0].Values
	for _, field := range []string{"event_id", "event_seq", "type", "ts", "payload"} {
		if _, ok := values[field]; !ok {
			t.Fatalf("field %q missing in stream entry: %v", field, values)
		}
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(values["payload"].(string)), &payload); err != nil {
		t.Fatalf("payload unmarshal error = %v", err)
	}
}

func TestStreamPublisher_TrimMaxLen(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newTestRedis(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	publisher := NewPublisher(client, clock)
	botID := uuid.Must(uuid.NewRandom())

	for i := 0; i < 10050; i++ {
		if _, _, err := publisher.Publish(ctx, Event{BotID: botID, Type: "entry", Payload: []byte(`{"trade_id":1}`), TS: clock.Now()}); err != nil {
			t.Fatalf("Publish(%d) error = %v", i, err)
		}
	}

	length, err := client.XLen(ctx, streamKey(botID)).Result()
	if err != nil {
		t.Fatalf("XLen() error = %v", err)
	}
	if length < 10000 || length > 10100 {
		t.Fatalf("XLen = %d, want in [10000, 10100]", length)
	}
}
