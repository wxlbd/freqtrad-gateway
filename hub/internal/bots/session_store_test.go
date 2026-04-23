package bots

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

func TestSession_NoRecord_CallsLoginOnce(t *testing.T) {
	t.Parallel()

	botID := uuid.Must(uuid.NewRandom())
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	loginCalls := 0
	store := NewSessionStore(clock,
		func(ctx context.Context, gotBotID uuid.UUID) (*Session, error) {
			loginCalls++
			if gotBotID != botID {
				t.Fatalf("botID = %s, want %s", gotBotID, botID)
			}
			return &Session{AccessToken: "access-1", RefreshToken: "refresh-1", ExpiresAt: clock.Now().Add(15 * time.Minute), RefreshedAt: clock.Now()}, nil
		},
		func(context.Context, uuid.UUID, string) (*Session, error) {
			return nil, errors.New("refresh should not be called")
		},
	)

	session, err := store.Get(context.Background(), botID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if loginCalls != 1 {
		t.Fatalf("loginCalls = %d, want 1", loginCalls)
	}
	if session.AccessToken != "access-1" {
		t.Fatalf("AccessToken = %q, want access-1", session.AccessToken)
	}
}

func TestSession_NotExpired_ReturnsCached(t *testing.T) {
	t.Parallel()

	botID := uuid.Must(uuid.NewRandom())
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	loginCalls := 0
	refreshCalls := 0
	store := NewSessionStore(clock,
		func(context.Context, uuid.UUID) (*Session, error) {
			loginCalls++
			return &Session{AccessToken: "access-1", RefreshToken: "refresh-1", ExpiresAt: clock.Now().Add(15 * time.Minute), RefreshedAt: clock.Now()}, nil
		},
		func(context.Context, uuid.UUID, string) (*Session, error) {
			refreshCalls++
			return nil, errors.New("refresh should not be called")
		},
	)

	if _, err := store.Get(context.Background(), botID); err != nil {
		t.Fatalf("first Get() error = %v", err)
	}
	clock.Advance(14 * time.Minute)
	if _, err := store.Get(context.Background(), botID); err != nil {
		t.Fatalf("second Get() error = %v", err)
	}

	if loginCalls != 1 || refreshCalls != 0 {
		t.Fatalf("loginCalls=%d refreshCalls=%d, want 1 and 0", loginCalls, refreshCalls)
	}
}

func TestSession_NearExpiry_RefreshesWithoutLogin(t *testing.T) {
	t.Parallel()

	botID := uuid.Must(uuid.NewRandom())
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	loginCalls := 0
	refreshCalls := 0
	store := NewSessionStore(clock,
		func(context.Context, uuid.UUID) (*Session, error) {
			loginCalls++
			return &Session{AccessToken: "access-1", RefreshToken: "refresh-1", ExpiresAt: clock.Now().Add(15 * time.Minute), RefreshedAt: clock.Now()}, nil
		},
		func(context.Context, uuid.UUID, string) (*Session, error) {
			refreshCalls++
			return &Session{AccessToken: "access-2", RefreshToken: "refresh-1", ExpiresAt: clock.Now().Add(15 * time.Minute), RefreshedAt: clock.Now()}, nil
		},
	)

	if _, err := store.Get(context.Background(), botID); err != nil {
		t.Fatalf("first Get() error = %v", err)
	}
	clock.Advance(14*time.Minute + 10*time.Second)
	session, err := store.Get(context.Background(), botID)
	if err != nil {
		t.Fatalf("second Get() error = %v", err)
	}

	if loginCalls != 1 || refreshCalls != 1 {
		t.Fatalf("loginCalls=%d refreshCalls=%d, want 1 and 1", loginCalls, refreshCalls)
	}
	if session.AccessToken != "access-2" {
		t.Fatalf("AccessToken = %q, want access-2", session.AccessToken)
	}
}

func TestSession_RefreshFail_FallbackLogin(t *testing.T) {
	t.Parallel()

	botID := uuid.Must(uuid.NewRandom())
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	loginCalls := 0
	refreshCalls := 0
	store := NewSessionStore(clock,
		func(context.Context, uuid.UUID) (*Session, error) {
			loginCalls++
			return &Session{AccessToken: "access-login", RefreshToken: "refresh-login", ExpiresAt: clock.Now().Add(15 * time.Minute), RefreshedAt: clock.Now()}, nil
		},
		func(context.Context, uuid.UUID, string) (*Session, error) {
			refreshCalls++
			return nil, &httpx.APIError{Status: http.StatusUnauthorized, Code: "BOT_AUTH_EXPIRED", Message: "expired"}
		},
	)

	if _, err := store.Get(context.Background(), botID); err != nil {
		t.Fatalf("first Get() error = %v", err)
	}
	clock.Advance(14*time.Minute + 10*time.Second)
	session, err := store.Get(context.Background(), botID)
	if err != nil {
		t.Fatalf("second Get() error = %v", err)
	}

	if loginCalls != 2 || refreshCalls != 1 {
		t.Fatalf("loginCalls=%d refreshCalls=%d, want 2 and 1", loginCalls, refreshCalls)
	}
	if session.AccessToken != "access-login" {
		t.Fatalf("AccessToken = %q, want access-login", session.AccessToken)
	}
}

func TestSession_BothFail_ReturnsBotAuthExpired(t *testing.T) {
	t.Parallel()

	botID := uuid.Must(uuid.NewRandom())
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	loginCalls := 0
	refreshCalls := 0
	store := NewSessionStore(clock,
		func(context.Context, uuid.UUID) (*Session, error) {
			loginCalls++
			return nil, &httpx.APIError{Status: http.StatusUnauthorized, Code: "BOT_AUTH_EXPIRED", Message: "expired"}
		},
		func(context.Context, uuid.UUID, string) (*Session, error) {
			refreshCalls++
			return nil, &httpx.APIError{Status: http.StatusUnauthorized, Code: "BOT_AUTH_EXPIRED", Message: "expired"}
		},
	)

	store.sessions[botID] = &Session{AccessToken: "access-1", RefreshToken: "refresh-1", ExpiresAt: clock.Now().Add(15 * time.Minute), RefreshedAt: clock.Now()}
	clock.Advance(14*time.Minute + 10*time.Second)
	_, err := store.Get(context.Background(), botID)
	if err == nil {
		t.Fatal("Get() error = nil, want error")
	}

	var apiErr *httpx.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T, want *httpx.APIError", err)
	}
	if apiErr.Code != "BOT_AUTH_EXPIRED" {
		t.Fatalf("error.code = %q, want BOT_AUTH_EXPIRED", apiErr.Code)
	}
	if loginCalls != 1 || refreshCalls != 1 {
		t.Fatalf("loginCalls=%d refreshCalls=%d, want 1 and 1", loginCalls, refreshCalls)
	}
}
