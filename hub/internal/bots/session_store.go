package bots

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

type Session struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
	RefreshedAt  time.Time
}

type LoginFunc func(ctx context.Context, botID uuid.UUID) (*Session, error)
type RefreshFunc func(ctx context.Context, botID uuid.UUID, refreshToken string) (*Session, error)

type SessionStore struct {
	mu       sync.Mutex
	sessions map[uuid.UUID]*Session
	clock    platformclock.Clock
	login    LoginFunc
	refresh  RefreshFunc
}

func NewSessionStore(clk platformclock.Clock, login LoginFunc, refresh RefreshFunc) *SessionStore {
	if clk == nil {
		clk = platformclock.RealClock{}
	}
	return &SessionStore{
		sessions: make(map[uuid.UUID]*Session),
		clock:    clk,
		login:    login,
		refresh:  refresh,
	}
}

func (s *SessionStore) Get(ctx context.Context, botID uuid.UUID) (*Session, error) {
	s.mu.Lock()
	session, ok := s.sessions[botID]
	if ok && !s.clock.Now().After(session.ExpiresAt.Add(-60*time.Second)) {
		cloned := *session
		s.mu.Unlock()
		return &cloned, nil
	}
	s.mu.Unlock()

	if !ok {
		return s.loginAndStore(ctx, botID)
	}

	refreshed, err := s.refresh(ctx, botID, session.RefreshToken)
	if err == nil {
		s.store(botID, refreshed)
		return refreshed, nil
	}

	loggedIn, loginErr := s.login(ctx, botID)
	if loginErr != nil {
		return nil, &httpx.APIError{Status: 502, Code: "BOT_AUTH_EXPIRED", Message: "bot auth expired"}
	}
	s.store(botID, loggedIn)
	return loggedIn, nil
}

func (s *SessionStore) Invalidate(botID uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, botID)
}

func (s *SessionStore) loginAndStore(ctx context.Context, botID uuid.UUID) (*Session, error) {
	session, err := s.login(ctx, botID)
	if err != nil {
		return nil, err
	}
	s.store(botID, session)
	return session, nil
}

func (s *SessionStore) store(botID uuid.UUID, session *Session) {
	if session == nil {
		return
	}
	cloned := *session
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[botID] = &cloned
}
