package events

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
)

type Event struct {
	BotID   uuid.UUID
	Type    string
	Payload []byte
	TS      time.Time
}

type Publisher struct {
	redis *redis.Client
	clock platformclock.Clock
}

func NewPublisher(client *redis.Client, clk platformclock.Clock) *Publisher {
	if clk == nil {
		clk = platformclock.RealClock{}
	}
	return &Publisher{redis: client, clock: clk}
}

func (p *Publisher) Publish(ctx context.Context, ev Event) (uuid.UUID, int64, error) {
	eventID := uuid.Must(uuid.NewRandom())
	seq, err := p.redis.Incr(ctx, seqKey(ev.BotID)).Result()
	if err != nil {
		return uuid.Nil, 0, err
	}
	ts := ev.TS
	if ts.IsZero() {
		ts = p.clock.Now()
	}
	_, err = p.redis.XAdd(ctx, &redis.XAddArgs{
		Stream: streamKey(ev.BotID),
		MaxLen: 10000,
		Approx: true,
		Values: map[string]any{
			"event_id":  eventID.String(),
			"event_seq": seq,
			"type":      ev.Type,
			"ts":        ts.UTC().Format(time.RFC3339),
			"payload":   string(ev.Payload),
		},
	}).Result()
	if err != nil {
		return uuid.Nil, 0, err
	}
	return eventID, seq, nil
}
