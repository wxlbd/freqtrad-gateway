//go:build integration

package events

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/redisx"
	"github.com/redis/go-redis/v9"
)

func TestLease_AcquireExclusive(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newTestRedis(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	botID := uuid.Must(uuid.NewRandom())

	managerA := NewManager(client, clock, "owner-a")
	managerB := NewManager(client, clock, "owner-b")

	_, okA, err := managerA.Acquire(ctx, botID)
	if err != nil {
		t.Fatalf("Acquire(owner-a) error = %v", err)
	}
	_, okB, err := managerB.Acquire(ctx, botID)
	if err != nil {
		t.Fatalf("Acquire(owner-b) error = %v", err)
	}
	if okA == okB {
		t.Fatalf("okA=%v okB=%v, want exactly one true", okA, okB)
	}
}

func TestLease_RenewKeepsOwnership(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newTestRedis(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	botID := uuid.Must(uuid.NewRandom())

	manager := NewManager(client, clock, "owner-a")
	lease, ok, err := manager.Acquire(ctx, botID)
	if err != nil || !ok {
		t.Fatalf("Acquire() ok=%v err=%v, want ok=true err=nil", ok, err)
	}
	if err := manager.Renew(ctx, lease); err != nil {
		t.Fatalf("Renew() error = %v", err)
	}
	ttl, err := client.TTL(ctx, leaseKey(botID)).Result()
	if err != nil {
		t.Fatalf("TTL() error = %v", err)
	}
	if ttl <= 0 || ttl > 30*time.Second {
		t.Fatalf("TTL = %s, want (0s, 30s]", ttl)
	}
}

func TestLease_RenewFailsAfterExpiry(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newTestRedis(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	botID := uuid.Must(uuid.NewRandom())

	managerA := NewManager(client, clock, "owner-a")
	managerB := NewManager(client, clock, "owner-b")
	lease, ok, err := managerA.Acquire(ctx, botID)
	if err != nil || !ok {
		t.Fatalf("Acquire() ok=%v err=%v, want ok=true err=nil", ok, err)
	}
	if err := client.Del(ctx, leaseKey(botID)).Err(); err != nil {
		t.Fatalf("Del() error = %v", err)
	}
	clock.Advance(31 * time.Second)
	_, ok, err = managerB.Acquire(ctx, botID)
	if err != nil || !ok {
		t.Fatalf("Acquire(owner-b) ok=%v err=%v, want ok=true err=nil", ok, err)
	}
	err = managerA.Renew(ctx, lease)
	if err != ErrLeaseLost {
		t.Fatalf("Renew() error = %v, want %v", err, ErrLeaseLost)
	}
}

func TestLease_ReleaseOnlyOwnCanDelete(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := newTestRedis(t)
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	botID := uuid.Must(uuid.NewRandom())

	managerA := NewManager(client, clock, "owner-a")
	managerB := NewManager(client, clock, "owner-b")
	lease, ok, err := managerA.Acquire(ctx, botID)
	if err != nil || !ok {
		t.Fatalf("Acquire() ok=%v err=%v, want ok=true err=nil", ok, err)
	}
	foreignLease := &Lease{BotID: botID, OwnerID: "owner-b"}
	if err := managerB.Release(ctx, foreignLease); err != nil {
		t.Fatalf("Release(foreign) error = %v", err)
	}
	exists, err := client.Exists(ctx, leaseKey(botID)).Result()
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if exists != 1 {
		t.Fatalf("exists = %d, want 1", exists)
	}
	if err := managerA.Release(ctx, lease); err != nil {
		t.Fatalf("Release(owner) error = %v", err)
	}
	exists, err = client.Exists(ctx, leaseKey(botID)).Result()
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if exists != 0 {
		t.Fatalf("exists = %d, want 0", exists)
	}
}

func newTestRedis(t *testing.T) *redis.Client {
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
	t.Cleanup(func() {
		if err := container.Terminate(context.Background()); err != nil {
			t.Errorf("terminate redis error = %v", err)
		}
	})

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
	t.Cleanup(func() {
		_ = client.Close()
	})
	return client
}
