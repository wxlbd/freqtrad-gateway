package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/freqtrade/hub/internal/platform/postgres"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestAppNameConstant(t *testing.T) {
	t.Helper()

	if appName != "hub-gateway" {
		t.Fatalf("appName = %q, want %q", appName, "hub-gateway")
	}
}

func TestGatewayStartsAndResponds(t *testing.T) {
	t.Parallel()

	deps := startGatewayDeps(t)
	addr := freeAddr(t)
	cmd, stderr := startGatewayProcess(t, gatewayEnv(addr, deps, true))
	waitForGatewayReady(t, addr, cmd, stderr)

	req, err := http.NewRequest(http.MethodGet, "http://"+addr+"/api/hub/v1/bots", nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+makeGatewayJWT(t))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	defer resp.Body.Close()

	if got := resp.StatusCode; got != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want %d, body=%s stderr=%s", got, http.StatusOK, string(body), stderr.String())
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", got, "application/json")
	}
	terminateGateway(t, cmd)
}

func TestGatewayGracefulShutdown(t *testing.T) {
	t.Parallel()

	deps := startGatewayDeps(t)
	addr := freeAddr(t)
	cmd, stderr := startGatewayProcess(t, gatewayEnv(addr, deps, true))
	waitForGatewayReady(t, addr, cmd, stderr)

	start := time.Now()
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("Signal(SIGTERM) error = %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Wait() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("gateway did not exit within 5s")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("shutdown took %s, want <= 5s", time.Since(start))
	}
}

func TestGatewayHealthz_DoesNotRequireAuth(t *testing.T) {
	t.Parallel()

	deps := startGatewayDeps(t)
	addr := freeAddr(t)
	cmd, stderr := startGatewayProcess(t, gatewayEnv(addr, deps, true))
	waitForGatewayReady(t, addr, cmd, stderr)
	defer terminateGateway(t, cmd)

	resp, err := http.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	defer resp.Body.Close()

	if got := resp.StatusCode; got != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want %d, body=%s stderr=%s", got, http.StatusOK, string(body), stderr.String())
	}
}

func TestGatewayRegistersExtendedRoutes(t *testing.T) {
	t.Parallel()

	deps := startGatewayDeps(t)
	addr := freeAddr(t)
	cmd, stderr := startGatewayProcess(t, gatewayEnv(addr, deps, true))
	waitForGatewayReady(t, addr, cmd, stderr)
	defer terminateGateway(t, cmd)

	tests := []struct {
		name       string
		method     string
		path       string
		role       string
		body       io.Reader
		headers    map[string]string
		wantStatus int
	}{
		{
			name:       "worker claim route exists",
			method:     http.MethodPost,
			path:       "/api/hub/internal/v1/worker-tasks/claim",
			body:       strings.NewReader(`{"worker_id":"bt-1","task_type":"backtest"}`),
			headers:    map[string]string{"Content-Type": "application/json"},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "register bot requires authentication",
			method:     http.MethodPost,
			path:       "/api/hub/v1/bots",
			body:       strings.NewReader(`{"name":"a","base_url":"http://x","ws_base_url":"ws://x","mode":"trade_dry","credentials":{"username":"u","password":"p","ws_token":"w"}}`),
			headers:    map[string]string{"Content-Type": "application/json"},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "register bot requires operator role",
			method:     http.MethodPost,
			path:       "/api/hub/v1/bots",
			role:       "viewer",
			body:       strings.NewReader(`{"name":"a","base_url":"http://x","ws_base_url":"ws://x","mode":"trade_dry","credentials":{"username":"u","password":"p","ws_token":"w"}}`),
			headers:    map[string]string{"Content-Type": "application/json"},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "runtime config put requires idempotency key",
			method:     http.MethodPut,
			path:       "/api/hub/v1/bots/" + uuid.Must(uuid.NewRandom()).String() + "/config/runtime",
			role:       "operator",
			body:       strings.NewReader(`{"patches":[]}`),
			headers:    map[string]string{"Content-Type": "application/json"},
			wantStatus: http.StatusConflict,
		},
		{
			name:       "runtime config put unknown bot returns 404",
			method:     http.MethodPut,
			path:       "/api/hub/v1/bots/" + uuid.Must(uuid.NewRandom()).String() + "/config/runtime",
			role:       "operator",
			body:       strings.NewReader(`{"patches":[]}`),
			headers:    map[string]string{"Content-Type": "application/json", "Idempotency-Key": "idem-runtime-1"},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "runtime config get route exists",
			method:     http.MethodGet,
			path:       "/api/hub/v1/bots/" + uuid.Must(uuid.NewRandom()).String() + "/config",
			role:       "viewer",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "runtime config reload route exists",
			method:     http.MethodPost,
			path:       "/api/hub/v1/bots/" + uuid.Must(uuid.NewRandom()).String() + "/config/reload",
			role:       "operator",
			headers:    map[string]string{"Idempotency-Key": "idem-reload-1"},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "data snapshots list route exists",
			method:     http.MethodGet,
			path:       "/api/hub/v1/data-snapshots",
			role:       "viewer",
			wantStatus: http.StatusOK,
		},
		{
			name:       "pairlist get route exists",
			method:     http.MethodGet,
			path:       "/api/hub/v1/pairlists/not-a-uuid",
			role:       "viewer",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "manifest get route exists",
			method:     http.MethodGet,
			path:       "/api/hub/v1/launch-manifests/not-a-uuid",
			role:       "viewer",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "backtests create route exists",
			method:     http.MethodPost,
			path:       "/api/hub/v1/backtests",
			role:       "operator",
			body:       strings.NewReader(`{}`),
			headers:    map[string]string{"Content-Type": "application/json", "Idempotency-Key": "idem-1"},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "validations get route exists",
			method:     http.MethodGet,
			path:       "/api/hub/v1/backtests/not-a-uuid/validations",
			role:       "viewer",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "freqai route exists",
			method:     http.MethodGet,
			path:       "/api/hub/v1/bots/not-a-uuid/freqai/summary",
			role:       "viewer",
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest(tt.method, "http://"+addr+tt.path, tt.body)
			if err != nil {
				t.Fatalf("NewRequest() error = %v", err)
			}
			for key, value := range tt.headers {
				req.Header.Set(key, value)
			}
			if tt.role != "" {
				req.Header.Set("Authorization", "Bearer "+makeGatewayJWTWithRole(t, tt.role))
			}

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("Do() error = %v", err)
			}
			defer resp.Body.Close()

			if got := resp.StatusCode; got != tt.wantStatus {
				body, _ := io.ReadAll(resp.Body)
				t.Fatalf("status = %d, want %d, body=%s stderr=%s", got, tt.wantStatus, string(body), stderr.String())
			}
		})
	}
}

func TestGateway_MissingDBURL_FailsFast(t *testing.T) {
	t.Parallel()

	cmd := exec.Command(os.Args[0], "-test.run=TestGatewayProcessHelper")
	cmd.Env = append(os.Environ(),
		"GO_WANT_GATEWAY_PROCESS=1",
		"HUB_REDIS_URL=redis://localhost:56379/0",
		"HUB_S3_ENDPOINT=localhost:59000",
		"HUB_S3_ACCESS_KEY=hubadmin",
		"HUB_S3_SECRET_KEY=hubadminpw",
		"HUB_S3_BUCKET=hub-artifacts",
		"HUB_S3_USE_SSL=false",
		"HUB_JWT_SECRET=0123456789abcdef0123456789abcdef",
		"HUB_MASTER_KEY=0123456789abcdef0123456789abcdef",
	)
	var stderr strings.Builder
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		t.Fatal("Run() error = nil, want non-nil")
	}
	if !strings.Contains(stderr.String(), "CONFIG_INVALID") {
		t.Fatalf("stderr = %q, want contains CONFIG_INVALID", stderr.String())
	}
}

func TestGatewayProcessHelper(t *testing.T) {
	if os.Getenv("GO_WANT_GATEWAY_PROCESS") != "1" {
		return
	}
	main()
	os.Exit(0)
}

type gatewayDepsConfig struct {
	dbURL      string
	redisURL   string
	s3Endpoint string
}

func startGatewayProcess(t *testing.T, env []string) (*exec.Cmd, *strings.Builder) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestGatewayProcessHelper")
	cmd.Env = append(os.Environ(), append(env, "GO_WANT_GATEWAY_PROCESS=1")...)
	var stderr strings.Builder
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	})
	return cmd, &stderr
}

func terminateGateway(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("Signal(SIGTERM) error = %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Wait() error = %v", err)
	}
}

func waitForGatewayReady(t *testing.T, addr string, cmd *exec.Cmd, stderr *strings.Builder) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
			t.Fatalf("gateway exited early: stderr=%s", stderr.String())
		}
		resp, err := http.Get("http://" + addr + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("gateway at %s did not become ready: stderr=%s", addr, stderr.String())
}

func gatewayEnv(addr string, deps gatewayDepsConfig, includeDB bool) []string {
	env := []string{
		"HUB_HTTP_ADDR=" + addr,
		"HUB_REDIS_URL=" + deps.redisURL,
		"HUB_S3_ENDPOINT=" + deps.s3Endpoint,
		"HUB_S3_ACCESS_KEY=hubadmin",
		"HUB_S3_SECRET_KEY=hubadminpw",
		"HUB_S3_BUCKET=hub-artifacts",
		"HUB_S3_USE_SSL=false",
		"HUB_JWT_SECRET=0123456789abcdef0123456789abcdef",
		"HUB_MASTER_KEY=0123456789abcdef0123456789abcdef",
		"HUB_LOG_LEVEL=error",
	}
	if includeDB {
		env = append(env, "HUB_DB_URL="+deps.dbURL)
	}
	return env
}

func freeAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	defer listener.Close()
	return listener.Addr().String()
}

func makeGatewayJWT(t *testing.T) string {
	t.Helper()
	return makeGatewayJWTWithRole(t, "viewer")
}

func makeGatewayJWTWithRole(t *testing.T, role string) string {
	t.Helper()
	claims := jwt.MapClaims{
		"sub":  uuid.Must(uuid.NewRandom()).String(),
		"role": role,
		"typ":  "access",
		"exp":  time.Now().Add(time.Hour).Unix(),
		"iat":  time.Now().Unix(),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("SignedString() error = %v", err)
	}
	return token
}

func startGatewayDeps(t *testing.T) gatewayDepsConfig {
	t.Helper()
	ctx := context.Background()

	postgresContainer, dbURL := startPostgres(t, ctx)
	if err := postgres.Migrate(dbURL, postgres.MigrationFS()); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	redisContainer, redisURL := startRedis(t, ctx)
	minioContainer, endpoint := startMinIO(t, ctx)

	t.Cleanup(func() {
		_ = postgresContainer.Terminate(context.Background())
		_ = redisContainer.Terminate(context.Background())
		_ = minioContainer.Terminate(context.Background())
	})

	return gatewayDepsConfig{dbURL: dbURL, redisURL: redisURL, s3Endpoint: endpoint}
}

func startPostgres(t *testing.T, ctx context.Context) (testcontainers.Container, string) {
	t.Helper()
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
		t.Fatalf("start postgres error = %v", err)
	}
	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("postgres host error = %v", err)
	}
	port, err := container.MappedPort(ctx, "5432/tcp")
	if err != nil {
		t.Fatalf("postgres port error = %v", err)
	}
	return container, fmt.Sprintf("postgres://hub:hubpass@%s:%s/hub?sslmode=disable", normalizeHost(host), port.Port())
}

func startRedis(t *testing.T, ctx context.Context) (testcontainers.Container, string) {
	t.Helper()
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
	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("redis host error = %v", err)
	}
	port, err := container.MappedPort(ctx, "6379/tcp")
	if err != nil {
		t.Fatalf("redis port error = %v", err)
	}
	return container, fmt.Sprintf("redis://%s:%s/0", normalizeHost(host), port.Port())
}

func startMinIO(t *testing.T, ctx context.Context) (testcontainers.Container, string) {
	t.Helper()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "minio/minio:RELEASE.2024-06-28T09-06-49Z",
			ExposedPorts: []string{"9000/tcp"},
			Env: map[string]string{
				"MINIO_ROOT_USER":     "hubadmin",
				"MINIO_ROOT_PASSWORD": "hubadminpw",
			},
			Cmd:        []string{"server", "/data"},
			WaitingFor: wait.ForListeningPort("9000/tcp").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start minio error = %v", err)
	}
	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("minio host error = %v", err)
	}
	port, err := container.MappedPort(ctx, "9000/tcp")
	if err != nil {
		t.Fatalf("minio port error = %v", err)
	}
	return container, fmt.Sprintf("%s:%s", normalizeHost(host), port.Port())
}

func normalizeHost(host string) string {
	if host == "" {
		return "127.0.0.1"
	}
	if strings.Contains(host, ":") {
		return fmt.Sprintf("[%s]", host)
	}
	return host
}
