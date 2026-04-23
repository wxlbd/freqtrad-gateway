package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/httpx"
)

const (
	accessTokenTTL  = 15 * time.Minute
	refreshTokenTTL = 7 * 24 * time.Hour
)

type Service struct {
	repo      UserRepository
	jwtSecret []byte
	clock     platformclock.Clock
	logger    *slog.Logger
}

type tokenClaims struct {
	Role string `json:"role"`
	Type string `json:"typ"`
	jwt.RegisteredClaims
}

func NewService(repo UserRepository, jwtSecret string, clk platformclock.Clock, logger *slog.Logger) *Service {
	if clk == nil {
		clk = platformclock.RealClock{}
	}
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Service{
		repo:      repo,
		jwtSecret: []byte(jwtSecret),
		clock:     clk,
		logger:    logger,
	}
}

func (s *Service) Login(ctx context.Context, username, password string) (accessToken, refreshToken string, err error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return "", "", &httpx.APIError{Status: 400, Code: "VALIDATION_ERROR", Message: "username and password are required"}
	}

	user, err := s.repo.FindByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			s.logger.WarnContext(ctx, "login failed", "username", username, "reason", "user_not_found")
			return "", "", invalidCredentialsError()
		}
		return "", "", err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		s.logger.WarnContext(ctx, "login failed", "username", username, "reason", "password_mismatch")
		return "", "", invalidCredentialsError()
	}

	now := s.clock.Now()
	accessToken, err = s.signToken(user.ID.String(), user.Role, "access", now, now.Add(accessTokenTTL))
	if err != nil {
		return "", "", err
	}
	refreshToken, err = s.signToken(user.ID.String(), user.Role, "refresh", now, now.Add(refreshTokenTTL))
	if err != nil {
		return "", "", err
	}

	s.logger.InfoContext(ctx, "login succeeded", "username", username, "user_id", user.ID.String(), "role", user.Role)
	return accessToken, refreshToken, nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (string, error) {
	claims, err := s.parseToken(refreshToken)
	if err != nil {
		s.logger.WarnContext(ctx, "refresh failed", "reason", "invalid_token")
		return "", invalidCredentialsError()
	}
	if claims.Type != "refresh" {
		s.logger.WarnContext(ctx, "refresh failed", "reason", "wrong_token_type")
		return "", invalidCredentialsError()
	}

	now := s.clock.Now()
	return s.signToken(claims.Subject, claims.Role, "access", now, now.Add(accessTokenTTL))
}

func (s *Service) parseToken(tokenString string) (*tokenClaims, error) {
	claims := &tokenClaims{}
	parsedToken, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, jwt.ErrSignatureInvalid
		}
		return s.jwtSecret, nil
	})
	if err != nil {
		return nil, err
	}
	if !parsedToken.Valid {
		return nil, jwt.ErrSignatureInvalid
	}
	return claims, nil
}

func (s *Service) signToken(subject, role, tokenType string, issuedAt, expiresAt time.Time) (string, error) {
	claims := tokenClaims{
		Role: role,
		Type: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject,
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			ID:        uuid.Must(uuid.NewRandom()).String(),
		},
	}

	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.jwtSecret)
}

func invalidCredentialsError() *httpx.APIError {
	return &httpx.APIError{Status: 401, Code: "INVALID_CREDENTIALS", Message: "invalid credentials"}
}
