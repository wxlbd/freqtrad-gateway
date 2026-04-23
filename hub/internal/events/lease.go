package events

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
)

const leaseTTL = 30 * time.Second

var ErrLeaseLost = errors.New("lease lost")

type Lease struct {
	BotID   uuid.UUID
	OwnerID string
	Until   time.Time
}

type Manager struct {
	redis   *redis.Client
	clock   platformclock.Clock
	ownerID string
	prefix  string
}

func NewManager(client *redis.Client, clk platformclock.Clock, ownerID string) *Manager {
	if clk == nil {
		clk = platformclock.RealClock{}
	}
	return &Manager{redis: client, clock: clk, ownerID: ownerID, prefix: "hub:bot-owner:"}
}

func (m *Manager) Acquire(ctx context.Context, botID uuid.UUID) (*Lease, bool, error) {
	ok, err := m.redis.SetNX(ctx, leaseKey(botID), m.ownerID, leaseTTL).Result()
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, nil
	}
	return &Lease{BotID: botID, OwnerID: m.ownerID, Until: m.clock.Now().Add(leaseTTL)}, true, nil
}

func (m *Manager) Renew(ctx context.Context, lease *Lease) error {
	result, err := renewLeaseScript.Run(ctx, m.redis, []string{leaseKey(lease.BotID)}, lease.OwnerID, int(leaseTTL.Seconds())).Int()
	if err != nil {
		return err
	}
	if result == 0 {
		return ErrLeaseLost
	}
	lease.Until = m.clock.Now().Add(leaseTTL)
	return nil
}

func (m *Manager) Release(ctx context.Context, lease *Lease) error {
	_, err := releaseLeaseScript.Run(ctx, m.redis, []string{leaseKey(lease.BotID)}, lease.OwnerID).Int()
	return err
}

func leaseKey(botID uuid.UUID) string {
	return "hub:bot-owner:" + botID.String()
}

var renewLeaseScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("EXPIRE", KEYS[1], ARGV[2])
end
return 0
`)

var releaseLeaseScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
  return redis.call("DEL", KEYS[1])
end
return 0
`)
