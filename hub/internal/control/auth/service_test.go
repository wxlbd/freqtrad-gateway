//go:build integration

package auth

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"golang.org/x/crypto/bcrypt"

	platformclock "github.com/freqtrade/hub/internal/platform/clock"
	"github.com/freqtrade/hub/internal/platform/postgres"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const testJWTSecret = "0123456789abcdef0123456789abcdef"

func TestLogin_ReturnsJWTWithRoleClaim(t *testing.T) {
	t.Parallel()

	db := openTestDB(t)
	seedUser(t, db, "alice", "secret-123", "admin")

	service := NewService(NewRepository(db), testJWTSecret, platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))

	accessToken, _, err := service.Login(context.Background(), "alice", "secret-123")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	claims := parseTokenClaims(t, accessToken)
	if got := claims["role"]; got != "admin" {
		t.Fatalf("claims[role] = %v, want admin", got)
	}
	if got := claims["typ"]; got != "access" {
		t.Fatalf("claims[typ] = %v, want access", got)
	}
}

func TestRefresh_RotatesAccess(t *testing.T) {
	t.Parallel()

	db := openTestDB(t)
	seedUser(t, db, "alice", "secret-123", "admin")
	clock := platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC))
	service := NewService(NewRepository(db), testJWTSecret, clock, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))

	accessToken, refreshToken, err := service.Login(context.Background(), "alice", "secret-123")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	clock.Advance(time.Second)
	newAccessToken, err := service.Refresh(context.Background(), refreshToken)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}

	if newAccessToken == accessToken {
		t.Fatal("Refresh() returned the same access token")
	}
}

func TestLogin_DoesNotLeakPasswordInLogs(t *testing.T) {
	t.Parallel()

	db := openTestDB(t)
	seedUser(t, db, "alice", "secret-123", "admin")
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	service := NewService(NewRepository(db), testJWTSecret, platformclock.NewFakeClock(time.Date(2026, 4, 22, 12, 0, 0, 0, time.UTC)), logger)

	_, _, err := service.Login(context.Background(), "alice", "wrong-password")
	if err == nil {
		t.Fatal("Login() error = nil, want error")
	}
	if bytes.Contains(logs.Bytes(), []byte("wrong-password")) {
		t.Fatalf("logs leaked password: %q", logs.String())
	}
}

func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := startPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("postgres.Open() error = %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db.DB() error = %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	if err := db.Exec(`
		CREATE TABLE hub_users (
			id UUID PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL CHECK (role IN ('viewer','operator','admin')),
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE INDEX idx_hub_users_username ON hub_users(username);
	`).Error; err != nil {
		t.Fatalf("create hub_users table error = %v", err)
	}

	return db
}

func seedUser(t *testing.T, db *gorm.DB, username, password, role string) uuid.UUID {
	t.Helper()

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		t.Fatalf("bcrypt.GenerateFromPassword() error = %v", err)
	}

	userID := uuid.Must(uuid.NewRandom())
	if err := db.Exec(
		`INSERT INTO hub_users (id, username, password_hash, role) VALUES (?, ?, ?, ?)`,
		userID,
		username,
		string(passwordHash),
		role,
	).Error; err != nil {
		t.Fatalf("insert user error = %v", err)
	}

	return userID
}

func parseTokenClaims(t *testing.T, token string) jwt.MapClaims {
	t.Helper()

	parsedToken, err := jwt.NewParser(jwt.WithoutClaimsValidation()).Parse(token, func(token *jwt.Token) (any, error) {
		return []byte(testJWTSecret), nil
	})
	if err != nil {
		t.Fatalf("jwt.Parse() error = %v", err)
	}

	claims, ok := parsedToken.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("claims type = %T, want jwt.MapClaims", parsedToken.Claims)
	}

	return claims
}

func startPostgres(t *testing.T) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "postgres:16-alpine",
			ExposedPorts: []string{"5432/tcp"},
			Env: map[string]string{
				"POSTGRES_DB":       "hub",
				"POSTGRES_USER":     "hub",
				"POSTGRES_PASSWORD": "hubpass",
			},
			WaitingFor: wait.ForListeningPort("5432/tcp").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("failed to start postgres container: %v", err)
	}

	t.Cleanup(func() {
		if err := container.Terminate(context.Background()); err != nil {
			t.Errorf("failed to terminate postgres container: %v", err)
		}
	})

	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("failed to get postgres host: %v", err)
	}

	port, err := container.MappedPort(ctx, "5432/tcp")
	if err != nil {
		t.Fatalf("failed to get postgres port: %v", err)
	}

	dsn := fmt.Sprintf("postgres://hub:hubpass@%s:%s/hub?sslmode=disable", host, port.Port())
	waitForPostgresReady(t, dsn)
	return dsn
}

func waitForPostgresReady(t *testing.T, dsn string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for {
		db, err := gorm.Open(gormpostgres.Open(dsn), &gorm.Config{})
		if err == nil {
			sqlDB, dbErr := db.DB()
			if dbErr != nil {
				t.Fatalf("db.DB() error = %v", dbErr)
			}
			if pingErr := sqlDB.PingContext(ctx); pingErr == nil {
				_ = sqlDB.Close()
				return
			}
			_ = sqlDB.Close()
		}

		select {
		case <-ctx.Done():
			t.Fatalf("postgres did not become ready: %v", err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}
