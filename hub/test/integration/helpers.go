//go:build integration

package integration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/freqtrade/hub/internal/platform/objectstore"
	platformpostgres "github.com/freqtrade/hub/internal/platform/postgres"
)

const testJWTSecret = "0123456789abcdef0123456789abcdef"

type stackDeps struct {
	dbURL      string
	redisURL   string
	s3Endpoint string
	db         *gorm.DB
	sqlDB      *sql.DB
	store      objectstore.Client
	cleanup    func()
}

type gatewayProc struct {
	cmd    *exec.Cmd
	stderr *bytes.Buffer
	addr   string
}

func startStackDeps(t *testing.T) stackDeps {
	t.Helper()
	ctx := context.Background()
	postgresContainer, dbURL := startPostgres(t, ctx)
	redisContainer, redisURL := startRedis(t, ctx)
	minioContainer, s3Endpoint := startMinio(t, ctx)
	if err := platformpostgres.Migrate(dbURL, platformpostgres.MigrationFS()); err != nil {
		t.Fatalf("migrate test database error = %v", err)
	}
	db, err := gorm.Open(postgres.Open(dbURL), &gorm.Config{})
	if err != nil {
		t.Fatalf("open gorm db error = %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("open sql db error = %v", err)
	}
	store, err := objectstore.New(objectstore.Config{
		Endpoint:  s3Endpoint,
		AccessKey: "hubadmin",
		SecretKey: "hubadminpw",
		Bucket:    "hub-artifacts",
		UseSSL:    false,
	})
	if err != nil {
		t.Fatalf("create object store error = %v", err)
	}
	return stackDeps{
		dbURL: dbURL, redisURL: redisURL, s3Endpoint: s3Endpoint, db: db, sqlDB: sqlDB, store: store,
		cleanup: func() {
			_ = sqlDB.Close()
			_ = postgresContainer.Terminate(context.Background())
			_ = redisContainer.Terminate(context.Background())
			_ = minioContainer.Terminate(context.Background())
		},
	}
}

func startGateway(t *testing.T, deps stackDeps) gatewayProc {
	t.Helper()
	addr := freeAddr(t)
	_, file, _, _ := runtime.Caller(0)
	hubRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	cmd := exec.Command("go", "run", "./cmd/gateway")
	cmd.Dir = hubRoot
	cmd.Env = append(os.Environ(),
		"HUB_HTTP_ADDR="+addr,
		"HUB_DB_URL="+deps.dbURL,
		"HUB_REDIS_URL="+deps.redisURL,
		"HUB_S3_ENDPOINT="+deps.s3Endpoint,
		"HUB_S3_ACCESS_KEY=hubadmin",
		"HUB_S3_SECRET_KEY=hubadminpw",
		"HUB_S3_BUCKET=hub-artifacts",
		"HUB_S3_USE_SSL=false",
		"HUB_JWT_SECRET="+testJWTSecret,
		"HUB_MASTER_KEY="+testJWTSecret,
		"HUB_LOG_LEVEL=error",
	)
	var stderr bytes.Buffer
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start gateway error = %v", err)
	}
	waitForGateway(t, addr, &stderr)
	return gatewayProc{cmd: cmd, stderr: &stderr, addr: addr}
}

func stopGateway(t *testing.T, proc gatewayProc) {
	t.Helper()
	_ = proc.cmd.Process.Kill()
	_, _ = proc.cmd.Process.Wait()
}

func waitForGateway(t *testing.T, addr string, stderr *bytes.Buffer) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequest(http.MethodGet, "http://"+addr+"/api/hub/v1/bots", nil)
		req.Header.Set("Authorization", "Bearer "+makeGatewayJWT(t))
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("gateway not ready: %s", stderr.String())
}

func freeAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen error = %v", err)
	}
	defer listener.Close()
	return listener.Addr().String()
}

func makeGatewayJWT(t *testing.T) string {
	return makeGatewayJWTWithRole(t, "viewer")
}

func makeGatewayJWTWithRole(t *testing.T, role string) string {
	return makeGatewayJWTWithRoleAndSubject(t, role, uuid.Must(uuid.NewRandom()).String())
}

func makeGatewayJWTWithRoleAndSubject(t *testing.T, role, subject string) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":  subject,
		"role": role,
		"typ":  "access",
		"exp":  time.Now().Add(time.Hour).Unix(),
		"iat":  time.Now().Unix(),
	}).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("sign jwt error = %v", err)
	}
	return token
}

func startPostgres(t *testing.T, ctx context.Context) (testcontainers.Container, string) {
	t.Helper()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{Image: "postgres:16-alpine", ExposedPorts: []string{"5432/tcp"}, Env: map[string]string{"POSTGRES_DB": "hub", "POSTGRES_USER": "hub", "POSTGRES_PASSWORD": "hubpass"}, WaitingFor: wait.ForListeningPort("5432/tcp").WithStartupTimeout(2 * time.Minute)},
		Started:          true,
	})
	if err != nil {
		t.Fatalf("start postgres error = %v", err)
	}
	host, _ := container.Host(ctx)
	port, _ := container.MappedPort(ctx, "5432/tcp")
	return container, fmt.Sprintf("postgres://hub:hubpass@%s:%s/hub?sslmode=disable", host, port.Port())
}

func startRedis(t *testing.T, ctx context.Context) (testcontainers.Container, string) {
	t.Helper()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{Image: "redis:7.2-alpine", ExposedPorts: []string{"6379/tcp"}, WaitingFor: wait.ForListeningPort("6379/tcp").WithStartupTimeout(2 * time.Minute)},
		Started:          true,
	})
	if err != nil {
		t.Fatalf("start redis error = %v", err)
	}
	host, _ := container.Host(ctx)
	port, _ := container.MappedPort(ctx, "6379/tcp")
	return container, fmt.Sprintf("redis://%s:%s/0", host, port.Port())
}

func startMinio(t *testing.T, ctx context.Context) (testcontainers.Container, string) {
	t.Helper()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{Image: "minio/minio:RELEASE.2024-06-28T09-06-49Z", ExposedPorts: []string{"9000/tcp"}, Env: map[string]string{"MINIO_ROOT_USER": "hubadmin", "MINIO_ROOT_PASSWORD": "hubadminpw"}, Cmd: []string{"server", "/data"}, WaitingFor: wait.ForListeningPort("9000/tcp").WithStartupTimeout(2 * time.Minute)},
		Started:          true,
	})
	if err != nil {
		t.Fatalf("start minio error = %v", err)
	}
	host, _ := container.Host(ctx)
	port, _ := container.MappedPort(ctx, "9000/tcp")
	return container, fmt.Sprintf("%s:%s", host, port.Port())
}

func registerBot(t *testing.T, addr, name, wsURL string) string {
	return registerBotWithURLs(t, addr, name, "http://fake", wsURL, "trade_dry")
}

func registerBotWithURLs(t *testing.T, addr, name, baseURL, wsURL, mode string) string {
	t.Helper()
	body := strings.NewReader(fmt.Sprintf(`{"name":"%s","base_url":"%s","ws_base_url":"%s","mode":"%s","credentials":{"username":"u","password":"p","ws_token":"token"}}`, name, baseURL, wsURL, mode))
	req, _ := http.NewRequest(http.MethodPost, "http://"+addr+"/api/hub/v1/bots", body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+makeGatewayJWTWithRole(t, "operator"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("register bot error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		rawBody, _ := io.ReadAll(resp.Body)
		t.Fatalf("register bot status = %d, body = %s", resp.StatusCode, string(rawBody))
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode register bot response error = %v", err)
	}
	return payload["data"].(map[string]any)["id"].(string)
}
