# Freqtrade Compose Integration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为当前仓库交付一套可直接启动的双模式 Docker Compose 编排，把 `freqtrade`、`hub`、基础依赖、初始化任务和前端入口整合为一个可验证的本地开发栈。

**Architecture:** 以 `docker-compose.yml` 作为稳定基线，承载基础依赖、一次性初始化任务、长驻运行服务和静态 Web 反代；以 `docker-compose.dev.yml` 覆盖源码挂载、Go 热重载、Vite dev server 和 worker 双工具链开发镜像。数据库迁移、管理员初始化和默认 bot 初始化都从长驻服务启动链路中抽离为独立的一次性命令。

**Tech Stack:** Docker Compose、Go 1.22、Gin、GORM/Postgres、Redis、MinIO、Nginx、Vite/React、`freqtradeorg/freqtrade:stable`、`air`

---

## File Structure

- `hub/cmd/migrate/main.go`
  数据库迁移唯一入口，只读取 `HUB_DB_URL`，不启动 HTTP 服务。
- `hub/cmd/gateway/main.go`
  去掉启动期自动迁移，新增无鉴权 `/healthz`。
- `hub/cmd/gateway/main_test.go`
  验证 `/healthz` 不经 JWT，网关仍可正常启动与优雅退出。
- `hub/Makefile`
  把 `migrate` 与 `run-hub` 真正拆开。
- `hub/internal/platform/postgres/migrationfs.go`
  提供共享的迁移文件系统定位逻辑，避免 `gateway` 与 `migrate` 重复实现。
- `hub/internal/bots/repository.go`
  新增 `FindByName` 与 `RotateCredentials`，支撑 seed-bot 幂等更新地址与凭据。
- `hub/internal/bots/service.go`
  新增 `UpsertByName(ctx, RegisterInput)`，统一 seed 与后续幂等注册路径。
- `hub/internal/bots/service_test.go`
  验证 `UpsertByName` 会更新地址并轮换加密凭据。
- `hub/internal/bots/repository_test.go`
  验证按名称查询与凭据轮换的持久化行为。
- `hub/cmd/seed-user/main.go`
  默认管理员一次性初始化入口，缺少 bootstrap 环境变量直接失败。
- `hub/cmd/seed-user/main_test.go`
  验证管理员插入与重复运行更新密码/角色的幂等语义。
- `hub/cmd/seed-bot/main.go`
  默认 bot 一次性初始化入口，先验证 Freqtrade 登录，再调用 `UpsertByName`。
- `hub/cmd/seed-bot/main_test.go`
  用假 Freqtrade HTTP 服务验证登录校验和数据库写入。
- `hub/internal/platform/freqtradepaths/paths.go`
  统一解析 worker 使用的 `/freqtrade/user_data`、数据目录和策略目录，拒绝路径穿越。
- `hub/internal/platform/freqtradepaths/paths_test.go`
  验证 `DatadirRef` sanitize 规则和绝对路径解析结果。
- `hub/internal/data/worker.go`
  把 `data_dir` JSON 字段解释为逻辑 `DatadirRef`，运行前解析为绝对 `--datadir`。
- `hub/internal/data/worker_test.go`
  验证 `freqtrade download-data` 收到的参数是隔离后的绝对路径。
- `hub/internal/backtests/repository.go`
  创建回测任务时把 `data_snapshots.datadir_ref` 带进 `BacktestPayload`。
- `hub/internal/backtests/repository_test.go`
  验证回测任务 payload 写入了 `datadir_ref`。
- `hub/internal/backtests/worker.go`
  使用固定 `--userdir`、解析后的 `--datadir`，并把策略文件物化到 `/freqtrade/user_data/strategies/<task_id>/`。
- `hub/internal/backtests/worker_test.go`
  验证 CLI 参数、策略目录落点和任务结束后的清理。
- `.env.example`
  根级 compose 环境变量示例，覆盖 Hub 运行、bootstrap 用户、bootstrap bot 与可覆盖端口。
- `.gitignore`
  显式忽略根目录 `.env`。
- `user_data/config.json`
  本地 dry-run Freqtrade API 配置，和 seed-bot 默认凭据保持一致。
- `user_data/strategies/ComposeSampleStrategy.py`
  仓库内显式提供的最小策略文件，消除对镜像内样例策略的依赖。
- `hub/deploy/docker/Dockerfile.go`
  `hub-go-runtime` 构建文件，包含 `runtime` 与 `dev` target。
- `hub/deploy/docker/Dockerfile.worker`
  基础模式 worker 运行镜像，内置 Go worker 二进制与 `freqtrade` CLI。
- `hub/deploy/docker/Dockerfile.worker.dev`
  开发模式 worker 镜像，基于官方 Freqtrade 镜像叠加 Go 工具链与 `air`。
- `hub/deploy/docker/Dockerfile.web`
  构建静态前端并交给 Nginx 提供服务。
- `hub/deploy/nginx/default.conf`
  基础模式 Web 同域入口，只代理 `/api/hub/v1/` 和 `/api/hub/v1/ws`，拒绝 `/api/hub/internal/`。
- `hub/.air.gateway.toml`
  Gateway 开发热更新配置。
- `hub/.air.data-worker.toml`
  Data worker 开发热更新配置。
- `hub/.air.backtest-worker.toml`
  Backtest worker 开发热更新配置。
- `docker-compose.yml`
  基础模式统一编排。
- `docker-compose.dev.yml`
  开发模式 override。
- `hub/deploy/README.md`
  更新到统一 compose 启动方式与 smoke 验证命令。

### Task 1: 拆分迁移入口并新增 Gateway 存活探针

**Files:**
- Create: `hub/cmd/migrate/main.go`
- Create: `hub/internal/platform/postgres/migrationfs.go`
- Modify: `hub/cmd/gateway/main.go`
- Modify: `hub/cmd/gateway/main_test.go`
- Modify: `hub/Makefile`

- [ ] **Step 1: 先补一个失败的 `/healthz` 测试**

```go
func TestGatewayHealthz_DoesNotRequireAuth(t *testing.T) {
	t.Parallel()

	deps := startGatewayDeps(t)
	addr := freeAddr(t)
	cmd, stderr := startGatewayProcess(t, gatewayEnv(addr, deps, true))
	waitForGatewayReady(t, addr, cmd, stderr)
	defer terminateGateway(t, cmd)

	resp, err := http.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatalf("http.Get() error = %v", err)
	}
	defer resp.Body.Close()

	if got := resp.StatusCode; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
}
```

- [ ] **Step 2: 运行网关测试，确认当前缺口真实存在**

Run: `go test ./cmd/gateway -run 'TestGatewayHealthz_DoesNotRequireAuth|TestGatewayStartsAndResponds|TestGatewayGracefulShutdown' -count=1`

Expected: `TestGatewayHealthz_DoesNotRequireAuth` 失败，返回 `404` 或 `401`；其余现有用例维持通过。

- [ ] **Step 3: 实现迁移唯一入口和 `/healthz`**

```go
// hub/internal/platform/postgres/migrationfs.go
package postgres

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

func MigrationFS() fs.FS {
	_, file, _, _ := runtime.Caller(0)
	return os.DirFS(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}
```

```go
// hub/cmd/migrate/main.go
func run(context.Context) error {
	dsn, ok := os.LookupEnv("HUB_DB_URL")
	if !ok || dsn == "" {
		return fmt.Errorf("HUB_DB_URL is required")
	}
	return postgres.Migrate(dsn, postgres.MigrationFS())
}
```

```go
// hub/cmd/gateway/main.go
router := gin.New()
router.GET("/healthz", func(c *gin.Context) {
	c.Status(http.StatusOK)
})
router.Use(gin.Recovery(), httpx.RequestIDMiddleware())
```

```makefile
# hub/Makefile
migrate:
	GOCACHE=$(GOCACHE) $(GO) run ./cmd/migrate
```

同时删除 `hub/cmd/gateway/main.go` 中的 `postgres.Migrate(...)` 调用，并把旧的 `migrationFS()` 私有函数替换为 `postgres.MigrationFS()`。

- [ ] **Step 4: 重新跑网关测试**

Run: `go test ./cmd/gateway -run 'TestGatewayHealthz_DoesNotRequireAuth|TestGatewayStartsAndResponds|TestGatewayGracefulShutdown' -count=1`

Expected: 以上用例全部 `PASS`。

- [ ] **Step 5: 验证迁移命令现在是独立入口**

Run: `go test ./cmd/migrate -count=1`

Expected: `ok  	github.com/freqtrade/hub/cmd/migrate`

- [ ] **Step 6: Commit**

```bash
git add hub/cmd/migrate/main.go hub/internal/platform/postgres/migrationfs.go hub/cmd/gateway/main.go hub/cmd/gateway/main_test.go hub/Makefile
git commit -m "feat(gateway): 拆分数据库迁移入口"
```

### Task 2: 扩展 bots 仓储与服务的幂等 seed 能力

**Files:**
- Create: `hub/internal/bots/repository_test.go`
- Modify: `hub/internal/bots/repository.go`
- Modify: `hub/internal/bots/service.go`
- Modify: `hub/internal/bots/service_test.go`

- [ ] **Step 1: 先写失败的 repository/service 集成测试**

```go
func TestRepository_FindByName_ReturnsExistingBot(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	service := NewService(NewRepository(db), testMasterKey)
	created, err := service.Register(context.Background(), RegisterInput{
		Name: "compose-bot", BaseURL: "http://a", WSBaseURL: "ws://a",
		Mode: "trade_dry", Username: "u1", Password: "p1", WSToken: "w1",
	})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	got, err := NewRepository(db).FindByName(context.Background(), "compose-bot")
	if err != nil {
		t.Fatalf("FindByName() error = %v", err)
	}
	if got.ID != created.ID {
		t.Fatalf("id = %s, want %s", got.ID, created.ID)
	}
}

func TestService_UpsertByName_RotatesCredentialsAndURLs(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	service := NewService(NewRepository(db), testMasterKey)

	first, err := service.UpsertByName(context.Background(), RegisterInput{
		Name: "compose-bot", BaseURL: "http://a", WSBaseURL: "ws://a",
		Mode: "trade_dry", Username: "u1", Password: "p1", WSToken: "w1",
	})
	if err != nil {
		t.Fatalf("first UpsertByName() error = %v", err)
	}
	second, err := service.UpsertByName(context.Background(), RegisterInput{
		Name: "compose-bot", BaseURL: "http://b", WSBaseURL: "ws://b",
		Mode: "trade_dry", Username: "u2", Password: "p2", WSToken: "w2",
	})
	if err != nil {
		t.Fatalf("second UpsertByName() error = %v", err)
	}

	username, password, wsToken, err := service.GetDecryptedCredentials(context.Background(), second.ID)
	if err != nil {
		t.Fatalf("GetDecryptedCredentials() error = %v", err)
	}
	if first.ID != second.ID || second.BaseURL != "http://b" || username != "u2" || password != "p2" || wsToken != "w2" {
		t.Fatalf("upsert result mismatch: bot=%+v creds=(%q,%q,%q)", second, username, password, wsToken)
	}
}
```

- [ ] **Step 2: 运行 bots 集成测试，确认接口当前不存在**

Run: `go test -tags=integration ./internal/bots -run 'TestRepository_FindByName_ReturnsExistingBot|TestService_UpsertByName_RotatesCredentialsAndURLs' -count=1`

Expected: 编译失败或测试失败，提示 `FindByName` / `UpsertByName` 未定义。

- [ ] **Step 3: 实现 `FindByName`、`RotateCredentials` 和 `UpsertByName`**

```go
// hub/internal/bots/repository.go
func (r *Repository) FindByName(ctx context.Context, name string) (*Bot, error) {
	var model botModel
	if err := r.db.WithContext(ctx).Where("name = ?", name).Take(&model).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBotNotFound
		}
		return nil, err
	}
	return mapBot(model), nil
}

func (r *Repository) RotateCredentials(ctx context.Context, botID uuid.UUID, creds credentialModel) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var model botModel
		if err := tx.Take(&model, "id = ?", botID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrBotNotFound
			}
			return err
		}
		if err := tx.Model(&credentialModel{}).Where("id = ?", model.CredentialID).Updates(map[string]any{
			"username_enc": creds.UsernameEnc,
			"password_enc": creds.PasswordEnc,
			"ws_token_enc": creds.WSTokenEnc,
			"dek_wrapped":  creds.DEKWrapped,
			"nonce":        creds.Nonce,
			"key_version":  creds.KeyVersion,
		}).Error; err != nil {
			return err
		}
		return nil
	})
}
```

```go
// hub/internal/bots/service.go
func (s *Service) UpsertByName(ctx context.Context, in RegisterInput) (*Bot, error) {
	if err := validateRegisterInput(in); err != nil {
		return nil, err
	}
	existing, err := s.repo.FindByName(ctx, strings.TrimSpace(in.Name))
	if err == nil {
		creds, err := s.encryptCredentials(in)
		if err != nil {
			return nil, err
		}
		patch := BotPatch{BaseURL: &in.BaseURL, WSBaseURL: &in.WSBaseURL}
		if _, err := s.repo.Update(ctx, existing.ID, patch); err != nil {
			return nil, mapBotError(err)
		}
		if err := s.repo.RotateCredentials(ctx, existing.ID, creds); err != nil {
			return nil, mapBotError(err)
		}
		return s.repo.Get(ctx, existing.ID)
	}
	if !errors.Is(err, ErrBotNotFound) {
		return nil, err
	}
	return s.Register(ctx, in)
}
```

实现时把加密过程抽成 `encryptCredentials(in RegisterInput) (credentialModel, error)`，供 `Register` 和 `UpsertByName` 复用；不要在 `seed-bot` 命令里复制加密逻辑。

- [ ] **Step 4: 重新跑 bots 集成测试**

Run: `go test -tags=integration ./internal/bots -run 'TestRepository_FindByName_ReturnsExistingBot|TestService_UpsertByName_RotatesCredentialsAndURLs|TestRegister_PersistsEncryptedCreds|TestGetDecryptedCredentials_RoundTrip' -count=1`

Expected: 目标用例全部 `PASS`。

- [ ] **Step 5: Commit**

```bash
git add hub/internal/bots/repository.go hub/internal/bots/service.go hub/internal/bots/repository_test.go hub/internal/bots/service_test.go
git commit -m "feat(bots): 增加按名称幂等注册能力"
```

### Task 3: 增加管理员和默认 Bot 的一次性 seed 命令

**Files:**
- Create: `hub/cmd/seed-user/main.go`
- Create: `hub/cmd/seed-user/main_test.go`
- Create: `hub/cmd/seed-bot/main.go`
- Create: `hub/cmd/seed-bot/main_test.go`

- [ ] **Step 1: 先写两个会失败的命令测试**

```go
func TestSeedUser_Run_UpsertsAdminUser(t *testing.T) {
	t.Parallel()

	dsn := startSeedPostgres(t)
	db := openSeedDB(t, dsn)
	mustExec(t, db, `
		CREATE TABLE hub_users (
			id UUID PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`)
	t.Setenv("HUB_DB_URL", dsn)
	t.Setenv("HUB_BOOTSTRAP_ADMIN_USERNAME", "admin")
	t.Setenv("HUB_BOOTSTRAP_ADMIN_PASSWORD", "admin123456")
	t.Setenv("HUB_BOOTSTRAP_ADMIN_ROLE", "admin")

	if err := run(context.Background()); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	var gotRole string
	if err := db.Raw(`SELECT role FROM hub_users WHERE username = ?`, "admin").Row().Scan(&gotRole); err != nil {
		t.Fatalf("select role error = %v", err)
	}
	if gotRole != "admin" {
		t.Fatalf("role = %q, want admin", gotRole)
	}
}

func TestSeedBot_Run_ValidatesLoginAndUpsertsBot(t *testing.T) {
	t.Parallel()

	dsn := startSeedPostgres(t)
	db := openSeedDB(t, dsn)
	mustExec(t, db, `
		CREATE TABLE bot_credentials (
			id UUID PRIMARY KEY,
			username_enc BYTEA NOT NULL,
			password_enc BYTEA NOT NULL,
			ws_token_enc BYTEA NOT NULL,
			dek_wrapped BYTEA NOT NULL,
			nonce BYTEA NOT NULL,
			key_version INTEGER NOT NULL DEFAULT 1,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE bots (
			id UUID PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			mode TEXT NOT NULL,
			base_url TEXT NOT NULL,
			ws_base_url TEXT NOT NULL,
			credential_id UUID NOT NULL REFERENCES bot_credentials(id),
			running_launch_ref TEXT,
			state TEXT NOT NULL DEFAULT 'offline',
			api_version TEXT,
			version TEXT,
			force_entry_on BOOLEAN NOT NULL DEFAULT false,
			freqai_enabled BOOLEAN NOT NULL DEFAULT false,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)
	`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/token/login" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"a","refresh_token":"b"}`))
	}))
	defer server.Close()

	t.Setenv("HUB_DB_URL", dsn)
	t.Setenv("HUB_MASTER_KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("HUB_BOOTSTRAP_BOT_NAME", "compose-bot")
	t.Setenv("HUB_BOOTSTRAP_BOT_MODE", "trade_dry")
	t.Setenv("HUB_BOOTSTRAP_BOT_BASE_URL", server.URL)
	t.Setenv("HUB_BOOTSTRAP_BOT_WS_BASE_URL", "ws://freqtrade:8080")
	t.Setenv("HUB_BOOTSTRAP_BOT_USERNAME", "ftbot")
	t.Setenv("HUB_BOOTSTRAP_BOT_PASSWORD", "ftbotpass")
	t.Setenv("HUB_BOOTSTRAP_BOT_WS_TOKEN", "ws-secret")

	if err := run(context.Background()); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	var count int64
	if err := db.Table("bots").Where("name = ?", "compose-bot").Count(&count).Error; err != nil {
		t.Fatalf("count bot error = %v", err)
	}
	if count != 1 {
		t.Fatalf("bot count = %d, want 1", count)
	}
}
```

在两个命令测试文件里补三个本地 helper：

```go
func startSeedPostgres(t *testing.T) string
func openSeedDB(t *testing.T, dsn string) *gorm.DB
func mustExec(t *testing.T, db *gorm.DB, query string, args ...any)
```

`startSeedPostgres` / `openSeedDB` 直接从 [hub/internal/bots/service_test.go](/Users/wxl/GolandProjects/freqtrade/hub/internal/bots/service_test.go:1) 复制同等逻辑，避免在 `cmd/*` 测试里重新发明 testcontainer 和等待逻辑。

- [ ] **Step 2: 运行命令测试，确认入口尚不存在**

Run: `go test -tags=integration ./cmd/seed-user ./cmd/seed-bot -count=1`

Expected: 编译失败，提示包或 `run()` 未定义。

- [ ] **Step 3: 实现 `seed-user` 和 `seed-bot`**

```go
// hub/cmd/seed-user/main.go
func run(ctx context.Context) error {
	dsn := requiredEnv("HUB_DB_URL")
	username := requiredEnv("HUB_BOOTSTRAP_ADMIN_USERNAME")
	password := requiredEnv("HUB_BOOTSTRAP_ADMIN_PASSWORD")
	role := requiredEnv("HUB_BOOTSTRAP_ADMIN_ROLE")

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}

	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		return err
	}
	return db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "username"}},
		DoUpdates: clause.AssignmentColumns([]string{"password_hash", "role", "updated_at"}),
	}).Create(&auth.User{
		ID: uuid.Must(uuid.NewRandom()), Username: username, PasswordHash: string(hash), Role: role,
	}).Error
}
```

```go
// hub/cmd/seed-bot/main.go
func run(ctx context.Context) error {
	dsn := requiredEnv("HUB_DB_URL")
	masterKey := requiredEnv("HUB_MASTER_KEY")
	in := bots.RegisterInput{
		Name: requiredEnv("HUB_BOOTSTRAP_BOT_NAME"),
		Mode: requiredEnv("HUB_BOOTSTRAP_BOT_MODE"),
		BaseURL: requiredEnv("HUB_BOOTSTRAP_BOT_BASE_URL"),
		WSBaseURL: requiredEnv("HUB_BOOTSTRAP_BOT_WS_BASE_URL"),
		Username: requiredEnv("HUB_BOOTSTRAP_BOT_USERNAME"),
		Password: requiredEnv("HUB_BOOTSTRAP_BOT_PASSWORD"),
		WSToken: requiredEnv("HUB_BOOTSTRAP_BOT_WS_TOKEN"),
	}

	client := bots.NewFreqtradeClient(in.BaseURL, nil, &http.Client{})
	if _, _, _, err := client.Login(ctx, in.Username, in.Password); err != nil {
		return err
	}

	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		return err
	}
	_, err = bots.NewService(bots.NewRepository(db), masterKey).UpsertByName(ctx, in)
	return err
}
```

所有 bootstrap 环境变量都必须通过 `requiredEnv()` 读取；不要在命令里内置默认账号、默认 bot URL 或默认 token。

- [ ] **Step 4: 重新跑命令测试**

Run: `go test -tags=integration ./cmd/seed-user ./cmd/seed-bot -count=1`

Expected: 两个命令包全部 `PASS`。

- [ ] **Step 5: Commit**

```bash
git add hub/cmd/seed-user/main.go hub/cmd/seed-user/main_test.go hub/cmd/seed-bot/main.go hub/cmd/seed-bot/main_test.go
git commit -m "feat(seed): 增加管理员与默认机器人初始化"
```

### Task 4: 重构 worker 路径隔离和回测 payload 的 `datadir_ref`

**Files:**
- Create: `hub/internal/platform/freqtradepaths/paths.go`
- Create: `hub/internal/platform/freqtradepaths/paths_test.go`
- Modify: `hub/internal/data/worker.go`
- Modify: `hub/internal/data/worker_test.go`
- Modify: `hub/internal/backtests/repository.go`
- Modify: `hub/internal/backtests/repository_test.go`
- Modify: `hub/internal/backtests/worker.go`
- Modify: `hub/internal/backtests/worker_test.go`

- [ ] **Step 1: 写失败的路径与 payload 测试**

```go
func TestResolveDataDirRef_RejectsTraversal(t *testing.T) {
	t.Parallel()

	if _, err := ResolveDataDirRef("../escape"); err == nil {
		t.Fatal("ResolveDataDirRef() error = nil, want non-nil")
	}
}

func TestBacktestRepository_CreateTask_EmbedsDatadirRef(t *testing.T) {
	t.Parallel()

	repo, db := newTaskRepo(t)
	launchManifestID := uuid.Must(uuid.NewRandom())
	dataSnapshotID := uuid.Must(uuid.NewRandom())
	if err := db.Exec(`
		CREATE TABLE launch_manifests (
			id UUID PRIMARY KEY,
			config_ref TEXT NOT NULL
		);
		CREATE TABLE data_snapshots (
			id UUID PRIMARY KEY,
			datadir_ref TEXT NOT NULL,
			status TEXT NOT NULL
		)
	`).Error; err != nil {
		t.Fatalf("create tables error = %v", err)
	}
	if err := db.Exec(`INSERT INTO launch_manifests (id, config_ref) VALUES (?, ?)`, launchManifestID, "configs/demo.json").Error; err != nil {
		t.Fatalf("insert launch manifest error = %v", err)
	}
	if err := db.Exec(`INSERT INTO data_snapshots (id, datadir_ref, status) VALUES (?, ?, 'ready')`, dataSnapshotID, "data/binance_spot").Error; err != nil {
		t.Fatalf("insert data snapshot error = %v", err)
	}

	task, err := repo.CreateTask("idem-1", launchManifestID, dataSnapshotID, "strategies/demo.py")
	if err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}

	var payload BacktestPayload
	if err := json.Unmarshal(task.Payload, &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if payload.DatadirRef != "data/binance_spot" {
		t.Fatalf("DatadirRef = %q, want %q", payload.DatadirRef, "data/binance_spot")
	}
}

func TestBacktestWorker_RunOnce_UsesUserdirAndResolvedDatadir(t *testing.T) {
	t.Parallel()

	dataSnapshotID := uuid.Must(uuid.NewRandom())
	repo := &fakeBacktestTaskRepo{
		claimTask: newBacktestTask(t, BacktestPayload{
			DataSnapshotID: dataSnapshotID,
			StrategyRef:    "strategies/demo.py",
			ConfigRef:      "configs/demo.json",
			DatadirRef:     "data/binance_spot",
		}),
	}
	snapshotReader := &fakeSnapshotReader{statuses: map[uuid.UUID]string{dataSnapshotID: "ready"}}
	store := &fakeObjectStore{files: map[string][]byte{
		"strategies/demo.py": []byte("class Demo: pass"),
		"configs/demo.json":  []byte(`{"timeframe":"5m"}`),
	}}
	var captured []string
	worker := NewWorker(repo, snapshotReader, store, func(_ context.Context, _ string, args ...string) error {
		captured = append([]string{}, args...)
		return nil
	})

	if _, err := worker.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce() error = %v", err)
	}
	if !containsSequence(captured, []string{"--userdir", "/freqtrade/user_data"}) {
		t.Fatalf("args = %v, want --userdir /freqtrade/user_data", captured)
	}
	if !containsSequence(captured, []string{"--datadir", "/freqtrade/user_data/data/data/binance_spot"}) {
		t.Fatalf("args = %v, want resolved datadir", captured)
	}
}
```

- [ ] **Step 2: 运行相关测试，确认当前实现还没覆盖这些约束**

Run: `go test -tags=integration ./internal/data ./internal/backtests ./internal/platform/freqtradepaths -run 'TestResolveDataDirRef_RejectsTraversal|TestBacktestRepository_CreateTask_EmbedsDatadirRef|TestBacktestWorker_RunOnce_UsesUserdirAndResolvedDatadir' -count=1`

Expected: 编译失败或断言失败，提示 `ResolveDataDirRef` / `DatadirRef` 尚不存在，或 CLI 参数仍是旧值。

- [ ] **Step 3: 实现统一路径解析和 worker 参数改造**

```go
// hub/internal/platform/freqtradepaths/paths.go
const UserDir = "/freqtrade/user_data"

func ResolveDataDirRef(ref string) (string, error) {
	trimmed := strings.TrimSpace(ref)
	if trimmed == "" {
		return "", fmt.Errorf("data_dir is required")
	}
	if filepath.IsAbs(trimmed) {
		return "", fmt.Errorf("data_dir must be relative")
	}
	cleaned := filepath.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("data_dir path traversal is not allowed")
	}
	return filepath.Join(UserDir, "data", cleaned), nil
}

func StrategyTaskDir(taskID uuid.UUID) string {
	return filepath.Join(UserDir, "strategies", taskID.String())
}
```

```go
// hub/internal/data/worker.go
type DataSyncPayload struct {
	DataSnapshotID uuid.UUID `json:"data_snapshot_id"`
	Exchange       string    `json:"exchange"`
	TradingMode    string    `json:"trading_mode"`
	Timeframes     []string  `json:"timeframes"`
	Pairs          []string  `json:"pairs"`
	Timerange      string    `json:"timerange"`
	DatadirRef     string    `json:"data_dir"`
}

resolvedDatadir, err := freqtradepaths.ResolveDataDirRef(payload.DatadirRef)
if err != nil {
	_ = w.repo.FailTask(ctx, task.ID, *task.LeaseID, "DATA_SYNC_INVALID_DATADIR", err.Error())
	return true, nil
}
args := []string{"download-data", "--exchange", payload.Exchange, "--trading-mode", payload.TradingMode, "--timerange", payload.Timerange, "--datadir", resolvedDatadir}
```

```go
// hub/internal/backtests/repository.go
var manifest struct{ ConfigRef string `gorm:"column:config_ref"` }
var snapshot struct{ DatadirRef string `gorm:"column:datadir_ref"` }
// ...先查 manifest，再查 snapshot.datadir_ref...
payload, err := json.Marshal(BacktestPayload{
	IdempotencyKey: idempotencyKey,
	LaunchManifestID: launchManifestID,
	StrategyRef: strategyRef,
	ConfigRef: manifest.ConfigRef,
	DataSnapshotID: dataSnapshotID,
	DatadirRef: snapshot.DatadirRef,
	ReproducibilityMode: "publishable",
})
```

```go
// hub/internal/backtests/worker.go
strategyDir := freqtradepaths.StrategyTaskDir(task.ID)
resolvedDatadir, err := freqtradepaths.ResolveDataDirRef(payload.DatadirRef)
if err != nil {
	_ = w.repo.FailTask(ctx, task.ID, *task.LeaseID, "BACKTEST_INVALID_DATADIR", err.Error())
	return true, nil
}
args := []string{
	"backtesting",
	"--strategy", filepath.Base(payload.StrategyRef),
	"--config", filepath.Join(tmpDir, filepath.Base(payload.ConfigRef)),
	"--userdir", freqtradepaths.UserDir,
	"--datadir", resolvedDatadir,
	"--export", "signals",
	"--backtest-directory", tmpDir,
}
```

策略文件要写到 `strategyDir`，任务结束时 `defer os.RemoveAll(strategyDir)` 与 `defer os.RemoveAll(tmpDir)` 一起清理。

- [ ] **Step 4: 重新跑 worker 与 backtests 测试**

Run: `go test -tags=integration ./internal/data ./internal/backtests ./internal/platform/freqtradepaths -count=1`

Expected: 三个包全部 `PASS`，并且 backtest worker 用例明确断言 `--userdir`、`--datadir` 和策略目录清理。

- [ ] **Step 5: Commit**

```bash
git add hub/internal/platform/freqtradepaths/paths.go hub/internal/platform/freqtradepaths/paths_test.go hub/internal/data/worker.go hub/internal/data/worker_test.go hub/internal/backtests/repository.go hub/internal/backtests/repository_test.go hub/internal/backtests/worker.go hub/internal/backtests/worker_test.go
git commit -m "fix(worker): 隔离回测与下载数据目录"
```

### Task 5: 补齐根级环境文件和 Freqtrade 最小资产

**Files:**
- Create: `.env.example`
- Create: `user_data/config.json`
- Create: `user_data/strategies/ComposeSampleStrategy.py`
- Modify: `.gitignore`

- [ ] **Step 1: 先写最小资产与环境变量文件**

```dotenv
# .env.example
HUB_DB_URL=postgres://hub:hub@postgres:5432/hub?sslmode=disable
HUB_REDIS_URL=redis://redis:6379/0
HUB_S3_ENDPOINT=minio:9000
HUB_S3_ACCESS_KEY=hubadmin
HUB_S3_SECRET_KEY=hubadminpw
HUB_S3_BUCKET=hub-artifacts
HUB_S3_USE_SSL=false
HUB_JWT_SECRET=0123456789abcdef0123456789abcdef
HUB_MASTER_KEY=abcdefghijklmnopqrstuvwxyzABCDEF
HUB_HTTP_ADDR=:8081
HUB_LOG_LEVEL=info
HUB_BOOTSTRAP_ADMIN_USERNAME=admin
HUB_BOOTSTRAP_ADMIN_PASSWORD=admin123456
HUB_BOOTSTRAP_ADMIN_ROLE=admin
HUB_BOOTSTRAP_BOT_NAME=compose-bot
HUB_BOOTSTRAP_BOT_MODE=trade_dry
HUB_BOOTSTRAP_BOT_BASE_URL=http://freqtrade:8080
HUB_BOOTSTRAP_BOT_WS_BASE_URL=ws://freqtrade:8080
HUB_BOOTSTRAP_BOT_USERNAME=ftbot
HUB_BOOTSTRAP_BOT_PASSWORD=ftbotpass
HUB_BOOTSTRAP_BOT_WS_TOKEN=ftbot-ws-token
FREQTRADE_HOST_PORT=8080
```

```gitignore
# .gitignore
.env
```

```json
{
  "dry_run": true,
  "trading_mode": "spot",
  "stake_currency": "USDT",
  "stake_amount": 100,
  "max_open_trades": 1,
  "timeframe": "5m",
  "exchange": {
    "name": "binance",
    "key": "",
    "secret": "",
    "ccxt_config": {},
    "ccxt_async_config": {},
    "pair_whitelist": ["BTC/USDT"],
    "pair_blacklist": []
  },
  "pairlists": [{"method": "StaticPairList"}],
  "api_server": {
    "enabled": true,
    "listen_ip_address": "0.0.0.0",
    "listen_port": 8080,
    "username": "ftbot",
    "password": "ftbotpass",
    "ws_token": "ftbot-ws-token"
  }
}
```

```python
from pandas import DataFrame
from freqtrade.strategy import IStrategy


class ComposeSampleStrategy(IStrategy):
    timeframe = "5m"
    can_short = False
    minimal_roi = {"0": 0.01}
    stoploss = -0.10

    def populate_indicators(self, dataframe: DataFrame, metadata: dict) -> DataFrame:
        return dataframe

    def populate_entry_trend(self, dataframe: DataFrame, metadata: dict) -> DataFrame:
        dataframe.loc[:, "enter_long"] = 0
        return dataframe

    def populate_exit_trend(self, dataframe: DataFrame, metadata: dict) -> DataFrame:
        dataframe.loc[:, "exit_long"] = 0
        return dataframe
```

- [ ] **Step 2: 基本静态校验**

Run: `python -m py_compile user_data/strategies/ComposeSampleStrategy.py`

Expected: 无输出，退出码 `0`。

- [ ] **Step 3: Commit**

```bash
git add .env.example .gitignore user_data/config.json user_data/strategies/ComposeSampleStrategy.py
git commit -m "chore(compose): 补齐本地环境变量与示例资产"
```

### Task 6: 构建基础运行镜像和 Nginx 同域反代

**Files:**
- Create: `hub/deploy/docker/Dockerfile.go`
- Create: `hub/deploy/docker/Dockerfile.worker`
- Create: `hub/deploy/docker/Dockerfile.web`
- Create: `hub/deploy/nginx/default.conf`

- [ ] **Step 1: 编写基础镜像文件**

```dockerfile
# hub/deploy/docker/Dockerfile.go
FROM golang:1.22-alpine AS builder
WORKDIR /src/hub
COPY hub/go.mod hub/go.sum ./
RUN go mod download
COPY hub/ ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/gateway ./cmd/gateway && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/migrate ./cmd/migrate && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/seed-user ./cmd/seed-user && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/seed-bot ./cmd/seed-bot

FROM golang:1.22-alpine AS dev
RUN go install github.com/air-verse/air@v1.61.5
WORKDIR /workspace/hub

FROM alpine:3.20 AS runtime
RUN apk add --no-cache ca-certificates wget
WORKDIR /app
COPY --from=builder /out/ /app/
```

```dockerfile
# hub/deploy/docker/Dockerfile.worker
FROM golang:1.22-alpine AS builder
WORKDIR /src/hub
COPY hub/go.mod hub/go.sum ./
RUN go mod download
COPY hub/ ./
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/data-worker ./cmd/data-worker && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/backtest-worker ./cmd/backtest-worker

FROM freqtradeorg/freqtrade:stable
WORKDIR /app
COPY --from=builder /out/ /app/
```

```dockerfile
# hub/deploy/docker/Dockerfile.web
FROM node:20-alpine AS build
WORKDIR /src/hub/web
COPY hub/web/package.json ./
RUN corepack enable && pnpm install --no-frozen-lockfile
COPY hub/web/ ./
RUN pnpm build

FROM nginx:1.27-alpine
COPY hub/deploy/nginx/default.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/hub/web/dist/ /usr/share/nginx/html
```

```nginx
server {
    listen 80;
    root /usr/share/nginx/html;
    index index.html;

    location /api/hub/internal/ {
        return 403;
    }

    location /api/hub/v1/ws {
        proxy_pass http://hub-gateway:8081;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
    }

    location /api/hub/v1/ {
        proxy_pass http://hub-gateway:8081;
        proxy_set_header Host $host;
    }

    location / {
        try_files $uri /index.html;
    }
}
```

- [ ] **Step 2: 构建镜像，确认 Dockerfile 语法与依赖完整**

Run:

```bash
docker build -f hub/deploy/docker/Dockerfile.go --target runtime .
docker build -f hub/deploy/docker/Dockerfile.worker .
docker build -f hub/deploy/docker/Dockerfile.web .
```

Expected: 三个基础镜像全部构建成功。

- [ ] **Step 3: Commit**

```bash
git add hub/deploy/docker/Dockerfile.go hub/deploy/docker/Dockerfile.worker hub/deploy/docker/Dockerfile.web hub/deploy/nginx/default.conf
git commit -m "feat(compose): 增加基础运行镜像"
```

### Task 7: 组装基础模式 `docker-compose.yml`

**Files:**
- Modify: `docker-compose.yml`

- [ ] **Step 1: 重写根 compose 为统一基础栈**

```yaml
services:
  postgres:
    image: postgres:16-alpine
    env_file: .env
    environment:
      POSTGRES_DB: hub
      POSTGRES_USER: hub
      POSTGRES_PASSWORD: hub
    ports: ["55432:5432"]
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U hub -d hub"]

  minio-init:
    image: minio/mc:RELEASE.2024-06-24T19-40-33Z
    depends_on:
      minio:
        condition: service_healthy
    restart: "no"

  hub-migrate:
    build:
      context: .
      dockerfile: hub/deploy/docker/Dockerfile.go
      target: runtime
    command: ["/app/migrate"]
    env_file: .env
    depends_on:
      postgres:
        condition: service_healthy
    restart: "no"

  hub-seed-user:
    build:
      context: .
      dockerfile: hub/deploy/docker/Dockerfile.go
      target: runtime
    command: ["/app/seed-user"]
    env_file: .env
    depends_on:
      hub-migrate:
        condition: service_completed_successfully
    restart: "no"

  freqtrade:
    image: freqtradeorg/freqtrade:stable
    env_file: .env
    volumes:
      - ./user_data:/freqtrade/user_data
    ports:
      - ${FREQTRADE_HOST_PORT:-8080}:8080
    command:
      ["trade","--logfile","/freqtrade/user_data/logs/freqtrade.log","--db-url","sqlite:////freqtrade/user_data/tradesv3.sqlite","--config","/freqtrade/user_data/config.json","--strategy","ComposeSampleStrategy"]
    healthcheck:
      test:
        ["CMD","python","-c","import urllib.request; urllib.request.urlopen('http://127.0.0.1:8080/api/v1/ping').read()"]

  hub-seed-bot:
    build:
      context: .
      dockerfile: hub/deploy/docker/Dockerfile.go
      target: runtime
    command: ["/app/seed-bot"]
    env_file: .env
    depends_on:
      hub-seed-user:
        condition: service_completed_successfully
      freqtrade:
        condition: service_healthy
    restart: "no"
```

长驻服务还要补齐：

- `hub-gateway`：依赖 `hub-migrate` 成功，健康检查访问 `http://127.0.0.1:8081/healthz`
- `hub-data-worker` / `hub-backtest-worker`：依赖 `hub-migrate` 成功，共享 `hub_worker_user_data` 命名卷
- `hub-web`：依赖 `hub-gateway` 健康，映射 `5173:80`

- [ ] **Step 2: 先做纯配置校验**

Run: `docker compose config`

Expected: 成功输出展开后的 compose 配置，无 YAML 错误。

- [ ] **Step 3: 做一次镜像与依赖级 smoke**

Run: `docker compose up --build -d`

Expected: `hub-migrate`、`hub-seed-user`、`hub-seed-bot` 最终 `exited (0)`，其余长驻服务进入 `running`。

- [ ] **Step 4: 基础行为验证**

Run: `curl -fsS -X POST http://127.0.0.1:5173/api/hub/v1/auth/login -H 'Content-Type: application/json' -d '{"username":"admin","password":"admin123456"}'`

Expected: 返回含 `access_token` 和 `refresh_token` 的 JSON。

- [ ] **Step 5: Commit**

```bash
git add docker-compose.yml
git commit -m "feat(compose): 增加基础模式容器编排"
```

### Task 8: 组装开发模式 override 与热更新镜像

**Files:**
- Create: `docker-compose.dev.yml`
- Create: `hub/deploy/docker/Dockerfile.worker.dev`
- Create: `hub/.air.gateway.toml`
- Create: `hub/.air.data-worker.toml`
- Create: `hub/.air.backtest-worker.toml`

- [ ] **Step 1: 编写 worker 开发镜像和 air 配置**

```dockerfile
# hub/deploy/docker/Dockerfile.worker.dev
FROM freqtradeorg/freqtrade:stable
RUN apt-get update && apt-get install -y curl tar && rm -rf /var/lib/apt/lists/*
RUN curl -fsSL https://go.dev/dl/go1.22.12.linux-amd64.tar.gz | tar -C /usr/local -xz
ENV PATH=/usr/local/go/bin:${PATH}
RUN go install github.com/air-verse/air@v1.61.5
WORKDIR /workspace/hub
```

```toml
# hub/.air.gateway.toml
root = "."
tmp_dir = "tmp/air-gateway"
[build]
cmd = "go build -o ./tmp/air-gateway/gateway ./cmd/gateway"
bin = "./tmp/air-gateway/gateway"
include_dir = ["cmd", "internal"]
exclude_dir = ["web", "tmp", "bin"]
```

`hub/.air.data-worker.toml` 和 `hub/.air.backtest-worker.toml` 只替换 `cmd` / `bin` 路径为各自 worker。

- [ ] **Step 2: 编写开发模式 compose override**

```yaml
services:
  hub-gateway:
    build:
      context: .
      dockerfile: hub/deploy/docker/Dockerfile.go
      target: dev
    working_dir: /workspace/hub
    volumes:
      - ./hub:/workspace/hub
      - hub_go_mod_cache:/go/pkg/mod
      - hub_go_build_cache:/root/.cache/go-build
    command: ["air", "-c", ".air.gateway.toml"]
    ports: ["8081:8081"]

  hub-data-worker:
    build:
      context: .
      dockerfile: hub/deploy/docker/Dockerfile.worker.dev
    working_dir: /workspace/hub
    volumes:
      - ./hub:/workspace/hub
      - hub_worker_user_data:/freqtrade/user_data
      - hub_go_mod_cache:/go/pkg/mod
      - hub_go_build_cache:/root/.cache/go-build
    command: ["air", "-c", ".air.data-worker.toml"]

  hub-backtest-worker:
    build:
      context: .
      dockerfile: hub/deploy/docker/Dockerfile.worker.dev
    working_dir: /workspace/hub
    volumes:
      - ./hub:/workspace/hub
      - hub_worker_user_data:/freqtrade/user_data
      - hub_go_mod_cache:/go/pkg/mod
      - hub_go_build_cache:/root/.cache/go-build
    command: ["air", "-c", ".air.backtest-worker.toml"]

  hub-web:
    image: node:20-alpine
    working_dir: /workspace
    environment:
      API_BASE_URL: http://hub-gateway:8081
    volumes:
      - ./hub/web:/workspace
      - hub_pnpm_store:/root/.local/share/pnpm/store
    command: ["sh", "-lc", "corepack enable && pnpm install && pnpm dev --host 0.0.0.0 --port 5173"]
    ports: ["5173:5173"]
```

- [ ] **Step 3: 校验开发模式配置**

Run: `docker compose -f docker-compose.yml -f docker-compose.dev.yml config`

Expected: 成功输出合并后的配置，无字段冲突。

- [ ] **Step 4: 验证开发栈能启动**

Run: `docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build -d`

Expected: `hub-web` 暴露 `5173`、`hub-gateway` 暴露 `8081`，两个 worker 能正常启动且容器内 `freqtrade` CLI 可用。

- [ ] **Step 5: Commit**

```bash
git add docker-compose.dev.yml hub/deploy/docker/Dockerfile.worker.dev hub/.air.gateway.toml hub/.air.data-worker.toml hub/.air.backtest-worker.toml
git commit -m "feat(compose): 增加开发模式热更新编排"
```

### Task 9: 跑 smoke 验证并更新运行文档

**Files:**
- Modify: `hub/deploy/README.md`

- [ ] **Step 1: 更新运行文档到统一 compose 入口**

````md
## 基础模式

```bash
cp .env.example .env
docker compose up --build
```

默认账号：

- Hub 管理员：`admin / admin123456`
- Freqtrade API：`ftbot / ftbotpass`

## 开发模式

```bash
cp .env.example .env
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build
```
````

文档里同时补充：

- `hub-migrate` 是迁移唯一入口
- `hub_worker_user_data` 与根目录 `./user_data` 分离
- Web 只代理 `/api/hub/v1`，不会暴露 `/api/hub/internal`

- [ ] **Step 2: 基础模式 smoke**

Run:

```bash
docker compose down -v
cp .env.example .env
docker compose up --build -d
docker compose ps
curl -fsS http://127.0.0.1:5173/ >/dev/null
curl -fsS -X POST http://127.0.0.1:5173/api/hub/v1/auth/login -H 'Content-Type: application/json' -d '{"username":"admin","password":"admin123456"}'
docker compose run --rm --entrypoint /bin/sh minio-init -c 'mc alias set local http://minio:9000 hubadmin hubadminpw >/dev/null && mc stat local/hub-artifacts >/dev/null'
```

Expected:

- `hub-gateway`、`hub-data-worker`、`hub-backtest-worker`、`hub-web`、`freqtrade` 为 `running`
- 一次性任务为 `exited (0)`
- 登录接口返回 token JSON
- `hub-artifacts` bucket 已存在

- [ ] **Step 3: 开发模式 smoke**

Run:

```bash
docker compose down -v
cp .env.example .env
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build -d
docker compose -f docker-compose.yml -f docker-compose.dev.yml ps
curl -fsS http://127.0.0.1:8081/healthz
```

Expected:

- `hub-web` 为 `5173` 上的 Vite dev server
- `hub-gateway` 的 `/healthz` 返回 `200`
- 两个 worker 都处于 `running`

- [ ] **Step 4: Commit**

```bash
git add hub/deploy/README.md
git commit -m "docs(deploy): 更新统一编排运行说明"
```

## Review Checklist

- [ ] Task 1 覆盖 spec §6.4、§9.3：迁移唯一入口、Gateway `/healthz`
- [ ] Task 2 覆盖 spec §7.2、§7.4：`UpsertByName`、凭据轮换、按名称幂等
- [ ] Task 3 覆盖 spec §7.1、§7.2：管理员 seed、bot seed、显式环境变量
- [ ] Task 4 覆盖 spec §5.2、§13.1：worker `userdir` / `datadir` 隔离、`DatadirRef`
- [ ] Task 5 覆盖 spec §8、§9.1：根级 `.env.example`、`.gitignore`、`dry_run=true`
- [ ] Task 6 覆盖 spec §5.1、§5.3：Go runtime、worker runtime、web runtime、Nginx 反代
- [ ] Task 7 覆盖 spec §4.2、§6、§9、§11：基础模式编排、依赖顺序、健康检查、fail-fast
- [ ] Task 8 覆盖 spec §10：开发模式 override、worker 双工具链、热更新
- [ ] Task 9 覆盖 spec §12、§14：smoke 验证与运行命令
