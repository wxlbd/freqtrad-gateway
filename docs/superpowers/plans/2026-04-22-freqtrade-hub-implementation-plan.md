# Freqtrade Hub 实施计划（细粒度版）

> **版本**: v0.5  
> **日期**: 2026-04-22  
> **语言**: 简体中文  
> **依据**: [设计文档 v0.5](/Users/wxl/GolandProjects/freqtrade/docs/superpowers/specs/2026-04-22-freqtrade-hub-design.md:1)  
> **目标**: 将 Freqtrade Hub 按"单任务单责任、可独立提交、可行为验证"的方式拆解成**可被中等能力大模型（含 Kimi 2.6、GPT-5.4、Claude Haiku 等）机械化完成**的实施任务。  
> **相比 v0.2 的增量**:
> - 新增 §3 技术栈强制清单，消除选型歧义
> - 新增 §4 共享代码约定，固化目录/错误/日志/测试/时间/ID 规范
> - 新增任务 00（仓库布局）
> - 继续拆分过大任务：04 → 04a/04b/04c；05 → 05a/05b/05c；12 → 12a/12b；15 → 15a/15b；17 → 17a/17b；21 → 21a/21b；25 → 25a/25b；30 → 30a/30b；31 → 31a/31b/31c；32 → 32a/32b/32c；33 → 33a/33b/33c；34 → 34a/34b/34c
> - 为所有迁移任务补充完整 CREATE TABLE DDL
> - 为所有 API 任务补充请求/响应 JSON 骨架
> - 所有验收标准改为"可机械验证"断言
> - 统一前端 HTTP 方案为原生 `fetch`；删除与 `axios` 相关的冲突描述
> - 修复不可机械验证的验收项、错误章节引用与测试工具命名漂移
>
> **相比 v0.4 的增量（v0.5）**:
> - **补齐端点覆盖缺口**：对比设计文档 §6.3 全量 API 清单，新增任务 10b（Bot CRUD + Actions）、13c（Gateway 服务组装）、19b（Data/Pairlist/Manifest 只读 handler）、24b（Backtest 公共 API handler）
> - **新增基础设施任务**：任务 03b（Makefile + Vite proxy）
> - **继续拆分过大任务**：12 → 12a/12b；13 → 13a/13b；25a → 25a-i/25a-ii
> - **修复依赖图不一致**：04a 前置移除 03；01/02 并行化
> - **修复里程碑引用错误**：M1 中 `TestAuthMiddleware_ValidToken_InjectsClaims` 更正为实际存在的测试名
> - **补齐 `.env.example`**：追加 `HUB_WORKER_TOKEN`、`HUB_RECURSIVE_THRESHOLD`
> - **改善验收精度**：`ComputeStartupBuffer` 算法语义明确化 + 补充非整数边界 case；Task 03 补超时；Task 22 补信号类型
> - **FreqAI 剩余 3 端点**明确标注为 v1.0 不实现，设计文档侧单独声明

---

## 1. 计划目标

本计划用于指导在当前仓库内新增 `hub/` 子应用，实现：

- 多 Freqtrade Bot 的统一接入、认证、状态聚合与实时事件分发
- 运行参数编辑、配置快照、`desired vs effective` 漂移检测
- 数据快照、Pairlist 快照、独立 Worker 回测与产物管理
- `lookahead-analysis` / `recursive-analysis` 质量闸门
- 基于 `launch_manifest` 的 dry-run / live 发布编排
- 条件化 FreqAI 可观测增强

当前已知运行基线：

- 本地 Freqtrade 版本为 `2026.3`
- 当前仅验证 `trade` 模式实例
- 默认依赖的上游能力仅限已验证接口与官方稳定能力
- `webserver mode`、Alpha 接口、FreqAI 均视为条件能力

---

## 2. 拆分原则

### 2.1 单任务完成定义

每个任务必须同时满足：

- 只解决一个主问题
- 最多影响一个主包和一个配套层
- 具备明确前置依赖
- 具备至少一条**可机械验证**的行为级验收（可直接 `go test` 或 `pnpm test` 断言）
- 可以单独提交，不依赖"后面再补"
- 单任务预期新增代码 ≤ 400 行（含测试）

### 2.2 验收标准要求

每个任务的验收标准必须覆盖至少一个维度：

- 接口行为（请求/响应字段精确断言）
- 状态迁移（数据库状态列精确断言）
- 数据落库（行数、字段值精确断言）
- 对象存储产物（key 存在、大小 > 0、content-type 精确）
- 审计/幂等副作用（审计表新增 1 行，`entry_hash` 与 `prev_hash` 链接）
- 前端可见行为（组件 DOM 文本或 `data-testid` 精确）
- 集成链路（端到端顺序事件精确）

**禁止**仅写"`go test ./...` 通过"或"功能可用"这类描述。每条验收都必须指明"断言什么字段=什么值"或"调用什么方法得到什么结果"。

### 2.3 任务边界要求

- 不在同一任务同时实现"模型 + 协议 + worker 进程 + UI"
- 不在同一任务同时实现"dry-run 发布 + live 发布"
- 不在同一任务同时实现"后端能力 + Playwright 收尾"
- `backtest`、`data_sync`、`validation` 虽共享 Worker 协议，但实现任务必须拆开

---

## 3. 技术栈强制清单

> 以下依赖是**强制选择**，任何任务不得替换为同功能的其他库，以避免弱模型各自挑库导致风格漂移。版本在 `hub/go.mod` 与 `hub/web/package.json` 首次引入时固定。

### 3.1 后端（Go）

| 领域 | 库 | 版本下限 | 用途 |
|------|----|---------|------|
| 语言 | Go | `1.22` | 模块声明 `go 1.22` |
| HTTP 框架 | `github.com/gin-gonic/gin` | `1.10.0` | 路由、中间件、JSON 绑定 |
| 日志 | `log/slog`（标准库） | - | 结构化日志；禁用 `log`/`fmt.Print` |
| 数据库 ORM | `gorm.io/gorm` + `gorm.io/driver/postgres` | `gorm 1.25.0` / `postgres 1.5.0` | Postgres 连接、模型映射、事务 |
| 迁移 | `github.com/golang-migrate/migrate/v4` | `4.17.0` | 嵌入 `hub/migrations/*.sql` |
| Redis | `github.com/redis/go-redis/v9` | `9.6.0` | 普通命令 + Stream |
| 对象存储 | `github.com/minio/minio-go/v7` | `7.0.70` | S3 兼容 |
| JWT | `github.com/golang-jwt/jwt/v5` | `5.2.0` | Hub 自发 token，`HS256` |
| 密码 hash | `golang.org/x/crypto/bcrypt` | 最新 | `cost=12` |
| UUID | `github.com/google/uuid` | `1.6.0` | 全表主键；新 ID 一律 `uuid.NewRandom()` |
| 加密 | `crypto/aes` + `crypto/cipher`（标准库） | - | `AES-256-GCM`，96-bit nonce，128-bit tag |
| 断言 | `github.com/stretchr/testify/require` | `1.9.0` | 测试失败 fail-fast |
| 容器化测试 | `github.com/testcontainers/testcontainers-go` | `0.31.0` | 集成测试起 PG/Redis/MinIO |
| HTTP 客户端 | `net/http`（标准库） | - | 上游 Freqtrade 调用；带 context 超时 |
| WebSocket | `github.com/coder/websocket` | `1.8.0` | 上游订阅 + 下游扇出 |

### 3.2 前端（TypeScript）

| 领域 | 库 | 版本下限 | 用途 |
|------|----|---------|------|
| 构建 | Vite | `5.3` | dev / build |
| 语言 | TypeScript | `5.4` | `strict: true` |
| 框架 | React | `18.3` | Hooks |
| 路由 | `react-router-dom` | `6.24` | `<RouterProvider>` + loader 守卫 |
| 状态 | `zustand` | `4.5` | Auth store、WS store |
| 请求 | `@tanstack/react-query` | `5.51` | REST 查询/失效 |
| HTTP | `fetch`（原生） | - | `apiClient` 封装；禁止 axios |
| 样式 | `tailwindcss` | `3.4` | JIT |
| 组件 | `shadcn/ui`（按需） | - | 基于 Radix |
| 图标 | `lucide-react` | `0.400` | 图标 |
| 表格/图表 | `@tanstack/react-table`、`recharts` | 最新 | 需要时引入 |
| 单元测试 | `vitest` + `@testing-library/react` | `vitest 1.6` | `pnpm test` |
| E2E | `@playwright/test` | `1.45` | 烟雾 |

### 3.3 本地基础设施版本

- Postgres `16`
- Redis `7.2`
- MinIO `RELEASE.2024-06-xx`（任选稳定版）
- 端口默认：Postgres `55432`、Redis `56379`、MinIO `59000/59001`（避免与宿主机常用端口冲突）

---

## 4. 共享代码约定

> 所有任务在编写代码前必读本节。本节内容不重复出现在单个任务里，但每个任务都默认适用。

### 4.1 Go 包分层与命名

每个业务领域目录（如 `hub/internal/bots`）内部遵循固定三层：

- `repository.go`：仅负责 GORM / Redis / 对象存储读写，**不得** import `net/http` 或其他业务领域包
- `service.go`：业务用例编排，**不得** import `net/http`；依赖 `Repository` 接口注入
- `handler.go`：HTTP 入出，解析请求 / 组装响应 / 调用 Service；**不得**直接访问 DB 客户端

禁反向依赖：`repository` → 不得 import `service`；`service` → 不得 import `handler`。

命名规范：

- 构造函数 `NewXxxService(deps...) *XxxService`
- 接口以功能命名，不加 `I` 前缀（`BotRepository` 而非 `IBotRepository`）
- 导出 struct 字段用 PascalCase，JSON tag 用 snake_case
- 错误变量以 `Err` 前缀：`var ErrBotNotFound = errors.New("bot not found")`

### 4.2 错误模型与 HTTP 错误响应

全局错误响应 struct（由任务 04c 落地）：

```go
// hub/internal/platform/httpx/errors.go
type ErrorBody struct {
    Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
    Code      string         `json:"code"`                // 见设计文档 §6.5
    Message   string         `json:"message"`             // 对用户可读
    Details   map[string]any `json:"details,omitempty"`   // 可选上下文
    RequestID string         `json:"request_id"`          // 从 ctx 取出
}

type APIError struct {
    Status  int
    Code    string
    Message string
    Details map[string]any
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }
```

所有 Service 方法在失败时返回 `*APIError` 或带 `errors.As` 可识别的 sentinel 错误；Handler 层统一通过 `httpx.WriteError(c, err)` 映射为 JSON。

### 4.3 日志与 context

- 全局 logger 为 `*slog.Logger`，由平台层构造后以 DI 传递
- 任何进入 HTTP / Worker 循环的函数**第一参数必须是 `ctx context.Context`**
- 标准字段键：`bot_id`、`task_id`、`request_id`、`actor_id`、`lease_id`、`event_seq`
- `request_id` 由 Gin 中间件生成或透传 `X-Request-ID`；中间件必须同时写入 `context.Context`、`gin.Context` 与响应头
- 禁用 `log` 与 `fmt.Print*`；集成测试除外

### 4.4 时间、ID、随机

- 所有业务代码通过 `clock.Clock` 接口获取时间（任务 05c 落地）
  ```go
  type Clock interface { Now() time.Time }
  ```
- 生产实现 `RealClock{}`；测试使用 `FakeClock{T}` 并手动 `Advance(d)`
- 禁止直接调用 `time.Now()`（平台层内部除外）
- 所有表主键默认 `uuid`（`uuid.UUID`，数据库列 `UUID NOT NULL`）
- 幂等 key 由客户端提供，服务端不自动生成
- 随机字节用 `crypto/rand.Read`

### 4.5 测试策略

- **单元测试**：Repository 测试使用真实 Postgres（testcontainers）；Service 测试 mock Repository 接口；Handler 测试用 `gin.Engine` + `httptest.NewRecorder`
- **集成测试**（任务 34a/34b）：在 `hub/test/integration/` 下，每个 test 启动完整栈
- **表驱动测试**：所有带多分支的函数用 table-driven 风格
- **断言**：统一 `require.Equal(t, want, have)` 风格，失败即停
- **Mock**：用手写 fake 结构体，不引入 `gomock` / `mockery`
- 每个测试文件一行 build tag 约定：普通单测无 tag；集成测试首行 `//go:build integration`

### 4.6 数据库与迁移

- 所有表主键：`id UUID PRIMARY KEY`
- 所有业务表包含：`created_at TIMESTAMPTZ NOT NULL DEFAULT now()`，写入行为层面可变的还加 `updated_at TIMESTAMPTZ NOT NULL DEFAULT now()`
- 时间列一律 `TIMESTAMPTZ`
- JSON 列一律 `JSONB NOT NULL DEFAULT '{}'::jsonb`
- 所有加密 blob 列 `BYTEA NOT NULL`
- 外键命名：`fk_{本表}_{被引表}`
- 索引命名：`idx_{本表}_{列}`
- 迁移文件成对出现（up-only，v0.3 不要求 down）；每个任务严格只修改自身迁移文件

### 4.7 通用 JSON envelope

前端→Hub REST 响应成功时：

```json
{
  "data": { /* 业务负载 */ },
  "meta": { /* 分页等 */ }
}
```

失败时返回 `ErrorBody`（见 §4.2）。

Hub→前端 WebSocket 消息 envelope（任务 15b 落地）：

```json
{
  "type": "entry|exit|new_candle|bot_state|backtest_progress|gateway_alert|...",
  "bot_id": "uuid",
  "event_id": "uuid",
  "event_seq": 12345,
  "ts": "2026-04-22T03:58:21Z",
  "data": { /* 业务负载 */ }
}
```

### 4.8 Freqtrade 版本约束

所有引用 `freqtrade` CLI 与 REST 的任务默认目标版本 `2026.3`，API 版本 `2.47`。Worker 在启动时调用 `/api/v1/version` 校验，不匹配则 `refuse_to_start`。

---

## 5. 推荐目录与迁移拆分

### 5.1 后端入口

- `hub/cmd/gateway/main.go`
- `hub/cmd/backtest-worker/main.go`
- `hub/cmd/data-worker/main.go`

### 5.2 平台层

- `hub/internal/platform/config/`
- `hub/internal/platform/httpx/`
- `hub/internal/platform/logging/`
- `hub/internal/platform/postgres/`
- `hub/internal/platform/redisx/`
- `hub/internal/platform/objectstore/`
- `hub/internal/platform/crypto/`
- `hub/internal/platform/clock/`

### 5.3 领域层

- `hub/internal/control/`
- `hub/internal/bots/`
- `hub/internal/events/`
- `hub/internal/runtimeconfig/`
- `hub/internal/data/`
- `hub/internal/backtests/`
- `hub/internal/deployments/`
- `hub/internal/freqai/`

### 5.4 API 与测试

- `hub/internal/api/`
- `hub/test/integration/`
- `hub/test/fixtures/`
- `hub/web/tests/`

### 5.5 建议迁移文件

- `hub/migrations/001_users_and_roles.sql`
- `hub/migrations/002_idempotency_and_audit.sql`
- `hub/migrations/003_bots_and_credentials.sql`
- `hub/migrations/004_runtime_config.sql`
- `hub/migrations/005_data_snapshots.sql`
- `hub/migrations/006_worker_tasks.sql`
- `hub/migrations/007_backtest_results.sql`
- `hub/migrations/008_launch_manifests_and_deployments.sql`

---

## 6. 里程碑总览

- **M0 仓库与骨架**: 任务 00-03
- **M1 平台层与聚合监控**: 任务 04a-15b
- **M2 运行参数管理**: 任务 16-17b
- **M3 回测任务系统**: 任务 18-25b
- **M4 发布与 FreqAI**: 任务 26-29
- **M5 前端**: 任务 30a-33c
- **M6 集成与运维**: 任务 34a-34c

---

## 7. 详细任务清单

## 任务 00：仓库布局与 hub/ 子目录初始化

- 执行状态：已完成（2026-04-22，已验证）
- 目标：在现有 Freqtrade 仓库根目录下约定 `hub/` 子目录，并声明 Go workspace。
- 前置依赖：无
- 涉及文件：
  - `go.work`
  - `hub/README.md`
  - `.gitignore`（追加 `hub/` 相关条目）
- 实现范围：
  - 根目录新建 `go.work`，`use ./hub`
  - `hub/README.md` 写明：模块定位、本地启动入口、与 `user_data/` 的关系（read-only 挂载到 data-worker；不与 Freqtrade Python 共享 Python 依赖）
  - `.gitignore` 追加：`hub/bin/`、`hub/web/node_modules/`、`hub/web/dist/`、`hub/.env`、`hub/tmp/`
- 验证命令：
  - `test -f go.work && grep -q "./hub" go.work`
  - `test -f hub/README.md`
- 验收标准：
  - `go.work` 首行 `go 1.22`；`use` 语句精确等于 `./hub`
  - `hub/README.md` 至少包含三段：`## 模块定位`、`## 本地启动`、`## 与 Freqtrade Python 仓库的关系`
  - `.gitignore` 新增条目全部存在，且 `grep -c "^hub/" .gitignore >= 3`
- 建议提交：`chore: 声明 hub go workspace 与目录布局`

## 任务 01：初始化 hub Go 模块骨架

- 执行状态：已完成（2026-04-22，已验证）
- 目标：创建 `hub/` Go 模块与 3 个入口 `main` 文件，仅保证可编译。
- 前置依赖：任务 00
- 涉及文件：
  - `hub/go.mod`
  - `hub/cmd/gateway/main.go`
  - `hub/cmd/gateway/main_test.go`
  - `hub/cmd/backtest-worker/main.go`
  - `hub/cmd/data-worker/main.go`
- 实现范围：
  - `hub/go.mod`：`module github.com/freqtrade/hub`，`go 1.22`
  - 各 `main.go` 仅包含 `package main; func main() { fmt.Println("<appName> starting"); }`
    - `appName` 常量三选一：`"hub-gateway"` / `"hub-backtest-worker"` / `"hub-data-worker"`
  - `hub/cmd/gateway/main_test.go` 用 `TestAppNameConstant(t)` 断言 `appName == "hub-gateway"`
- 验证命令：
  - `cd hub && go build ./cmd/...`
  - `cd hub && go test ./cmd/gateway -run TestAppNameConstant -v`
- 验收标准：
  - `go build ./cmd/...` 退出码 0，产生 3 个可执行文件（build 目录任意）
  - 测试 `TestAppNameConstant` 断言 `appName == "hub-gateway"` 通过
  - `hub/go.mod` 中 `go 1.22` 为首行 directive，且无任何第三方 require
- 建议提交：`feat(hub): 初始化 go 模块骨架`

## 任务 02：初始化前端工作区骨架

- 执行状态：已完成（2026-04-22，已验证）
- 目标：创建 `hub/web` 的 Vite + React + TS 骨架，固定技术栈依赖。
- 前置依赖：任务 00
- 涉及文件：
  - `hub/web/package.json`
  - `hub/web/tsconfig.json`
  - `hub/web/vite.config.ts`
  - `hub/web/tailwind.config.ts`
  - `hub/web/postcss.config.js`
  - `hub/web/src/main.tsx`
  - `hub/web/src/App.tsx`
  - `hub/web/src/App.test.tsx`
  - `hub/web/src/index.css`
  - `hub/web/index.html`
  - `hub/web/vitest.config.ts`
- 实现范围：
  - `package.json` 声明依赖（按 §3.2 强制清单；`"type": "module"`）
  - 脚本：`"dev"`、`"build"`、`"preview"`、`"test"`（`vitest run`）、`"lint"`（`tsc --noEmit`）
  - `tsconfig.json`：`"strict": true`、`"jsx": "react-jsx"`
  - `vite.config.ts` 配置 `server.proxy`：`"/api/hub"` 代理到 `http://localhost:8081`（与 `.env.example` 的 `HUB_HTTP_ADDR` 一致），确保前端 dev 可联调后端
  - `App.tsx` 渲染 `<h1 data-testid="app-heading">Freqtrade Hub</h1>`
  - `App.test.tsx`：`render(<App />); expect(screen.getByTestId('app-heading')).toHaveTextContent('Freqtrade Hub')`
  - `index.css` 引入 `@tailwind base/components/utilities`
- 验证命令：
  - `cd hub/web && pnpm install`
  - `cd hub/web && pnpm test`
  - `cd hub/web && pnpm build`
- 验收标准：
  - `pnpm test` 报告 `1 passed`
  - `pnpm build` 产出 `dist/index.html` 与至少 1 个 `dist/assets/*.js` 文件；`dist/index.html` 中精确包含 `<div id="root"></div>`
  - `package.json` 依赖版本满足 §3.2 下限
- 建议提交：`feat(hub-web): 初始化前端工作区`

## 任务 03：搭建本地开发依赖栈

- 执行状态：已完成（2026-04-22，已验证）
- 目标：提供可一键起的 Postgres 16 + Redis 7.2 + MinIO 开发依赖。
- 前置依赖：任务 01、02
- 涉及文件：
  - `hub/deploy/docker-compose.dev.yml`
  - `hub/deploy/.env.example`
  - `hub/deploy/README.md`
- 实现范围：
  - Postgres 16：容器名 `hub_pg`，暴露 `55432:5432`，账号密码 `hub/hub`，库名 `hub`
  - Redis 7.2：容器名 `hub_redis`，暴露 `56379:6379`，无密码
  - MinIO：容器名 `hub_minio`，暴露 `59000:9000`、`59001:9001`；root `hubadmin/hubadminpw`；启动 init 容器创建 bucket `hub-artifacts`
  - 所有服务带 `healthcheck`（pg: `pg_isready`；redis: `redis-cli ping`；minio: `/minio/health/ready`）
  - `.env.example` 含所有后续任务需要的环境变量（见下）
- `.env.example` 必须至少包含：
  ```dotenv
  HUB_DB_URL=postgres://hub:hub@localhost:55432/hub?sslmode=disable
  HUB_REDIS_URL=redis://localhost:56379/0
  HUB_S3_ENDPOINT=localhost:59000
  HUB_S3_ACCESS_KEY=hubadmin
  HUB_S3_SECRET_KEY=hubadminpw
  HUB_S3_BUCKET=hub-artifacts
  HUB_S3_USE_SSL=false
  HUB_JWT_SECRET=change-me-32-bytes-min-xxxxxxxxxx
  HUB_MASTER_KEY=change-me-32-bytes-min-xxxxxxxxxx
  HUB_LOG_LEVEL=info
  HUB_HTTP_ADDR=:8081
  HUB_WORKER_TOKEN=change-me-worker-secret
  HUB_RECURSIVE_THRESHOLD=0.02
  ```
- 验证命令：
  - `docker compose -f hub/deploy/docker-compose.dev.yml up -d`
  - `docker compose -f hub/deploy/docker-compose.dev.yml ps --format json | jq '.[].Health' | grep -v '"none"'`
  - `curl -fsS http://localhost:59000/minio/health/ready`
- 验收标准：
  - 三个服务在 `docker compose up -d` 后 **60s 内** `docker ps` 都显示 `healthy`
  - `hub-artifacts` bucket 在 MinIO 控制台可见（`mc ls` 或 API 断言）
  - `.env.example` 全部键存在且值非空；`grep -c '^HUB_' hub/deploy/.env.example >= 13`
- 建议提交：`feat(hub): 本地开发依赖栈`

## 任务 03b：Makefile 与常用 target

- 执行状态：已完成（2026-04-22，已验证）
- 目标：提供 `hub/Makefile`，统一本地开发常用命令入口。
- 前置依赖：任务 01、02、03
- 涉及文件：
  - `hub/Makefile`
- 实现范围：
  - 必须包含以下 target：
    ```makefile
    .PHONY: migrate run-hub run-backtest-worker run-data-worker test lint build

    migrate:          ## 执行数据库迁移
    	go run ./cmd/gateway migrate

    run-hub:          ## 启动 Gateway
    	go run ./cmd/gateway

    run-backtest-worker:
    	go run ./cmd/backtest-worker

    run-data-worker:
    	go run ./cmd/data-worker

    test:             ## 运行全部单元测试
    	go test ./... -count=1

    test-integration: ## 运行集成测试
    	go test -tags=integration ./... -count=1 -timeout 300s

    lint:             ## 类型检查 + vet
    	go vet ./...

    build:            ## 编译三个二进制
    	go build -o bin/ ./cmd/...
    ```
  - 每个 target 必须有 `##` 注释，`make help` 可打印
- 验证命令：
  - `make -C hub help`
  - `make -C hub build`
- 验收标准：
  - `make -C hub help` 输出至少 7 行，每行包含一个 target 名与 `##` 注释
  - `make -C hub build` 退出码 0，`hub/bin/` 下产生 3 个可执行文件
  - `grep -c '^[a-z]' hub/Makefile >= 7`
- 建议提交：`chore(hub): 添加 Makefile`

## 任务 04a：平台层配置加载

- 执行状态：已完成（2026-04-22，已验证）
- 目标：从环境变量加载配置到 `Config` struct；提供默认值与校验。
- 前置依赖：任务 01
- 涉及文件：
  - `hub/internal/platform/config/config.go`
  - `hub/internal/platform/config/config_test.go`
- 实现范围：
  ```go
  package config

  type Config struct {
      HTTPAddr     string // HUB_HTTP_ADDR, default ":8081"
      DBURL        string // HUB_DB_URL, required
      RedisURL     string // HUB_REDIS_URL, required
      S3Endpoint   string // HUB_S3_ENDPOINT, required
      S3AccessKey  string // HUB_S3_ACCESS_KEY, required
      S3SecretKey  string // HUB_S3_SECRET_KEY, required
      S3Bucket     string // HUB_S3_BUCKET, required
      S3UseSSL     bool   // HUB_S3_USE_SSL, default false
      JWTSecret    string // HUB_JWT_SECRET, required, len>=32
      MasterKey    string // HUB_MASTER_KEY, required, len>=32
      LogLevel     string // HUB_LOG_LEVEL, default "info"
  }

  func Load() (*Config, error) // 读取 os.Getenv；缺失必填时返回带 code=CONFIG_INVALID 的错误
  ```
- 验证命令：
  - `cd hub && go test ./internal/platform/config -v`
- 验收标准：
  - 表驱动测试 `TestLoad_FillsDefaults`：未设环境变量时 `HTTPAddr==":8081"`、`LogLevel=="info"`、`S3UseSSL==false`
  - 表驱动测试 `TestLoad_RequiresSecrets`：`HUB_JWT_SECRET` 长度 < 32 时返回 `ErrConfigInvalid`
  - 测试 `TestLoad_PicksUpAllFields`：覆盖所有字段的 env 解析
- 建议提交：`feat(hub): 平台层配置加载`

## 任务 04b：平台层结构化日志

- 执行状态：已完成（2026-04-22，已验证）
- 目标：提供 `slog.Logger` 构造函数，支持 JSON / text、不同级别。
- 前置依赖：任务 04a
- 涉及文件：
  - `hub/internal/platform/logging/logging.go`
  - `hub/internal/platform/logging/logging_test.go`
- 实现范围：
  ```go
  package logging
  func New(level string, jsonOutput bool) *slog.Logger
  // level 合法取值：debug|info|warn|error；其他返回 info 默认并 WARN 一次
  ```
- 验证命令：
  - `cd hub && go test ./internal/platform/logging -v`
- 验收标准：
  - `TestNew_RespectsLevel`：`New("warn", true)` 的 logger 调用 `Info` 不会写入输出 buffer（传入自定义 writer 验证）
  - `TestNew_JSONFormat`：输出一行是合法 JSON，包含 `"level"`、`"msg"` 字段
  - `TestNew_InvalidLevel_FallsBack`：`level=="garbage"` 时返回 non-nil logger 且一次性 WARN 提示回退到 info
- 建议提交：`feat(hub): 结构化日志`

## 任务 04c：平台层错误模型与 HTTP 响应

- 执行状态：已完成（2026-04-22，按 gin 基线实现）
- 目标：落地 §4.2 的 `APIError` / `ErrorBody` / `WriteError`。
- 前置依赖：任务 04a
- 涉及文件：
  - `hub/internal/platform/httpx/errors.go`
  - `hub/internal/platform/httpx/errors_test.go`
  - `hub/internal/platform/httpx/middleware.go`
- 实现范围：
  - `APIError`、`ErrorBody`、`ErrorDetail`（按 §4.2）
  - `func WriteError(c *gin.Context, err error)`
    - `*APIError` → 按 `Status/Code/Message` 输出
    - 其他 → `500 INTERNAL_ERROR`，不泄露内部消息
    - 响应体必为 `ErrorBody{Error: ...}` 结构
  - `func WriteJSON(c *gin.Context, status int, v any)` 辅助
  - `RequestIDMiddleware`：注入 `request_id` 到 `gin.Context`、`c.Request.Context()` 与响应头 `X-Request-ID`
- 验证命令：
  - `cd hub && go test ./internal/platform/httpx -v`
- 验收标准：
  - `TestWriteError_APIError_UsesCodeAndStatus`：`WriteError` 输入 `&APIError{Status:400, Code:"VALIDATION_ERROR", Message:"x"}`，响应 body JSON 解析后 `error.code=="VALIDATION_ERROR"`，响应头 `Content-Type==application/json`
  - `TestWriteError_Unknown_IsInternal`：输入 `errors.New("boom")`，响应 `status==500`、`error.code=="INTERNAL_ERROR"`，body 中不含子串 `"boom"`
  - `TestRequestIDMiddleware_SetsHeaderAndContext`：中间件执行后可通过 `RequestIDFromContext(c.Request.Context())` 取到与响应头 `X-Request-ID` 相同的值
- 建议提交：`feat(hub): http 错误模型`

## 任务 05a：平台层 Postgres 连接与迁移

- 执行状态：已完成（2026-04-22，按 gorm 基线实现）
- 目标：用 `gorm` 连接 Postgres，并用 `golang-migrate` 执行 `hub/migrations/*.sql`。
- 前置依赖：任务 04a、04c、03
- 涉及文件：
  - `hub/internal/platform/postgres/postgres.go`
  - `hub/internal/platform/postgres/migrate.go`
  - `hub/internal/platform/postgres/postgres_test.go`
  - `hub/migrations/.gitkeep`
- 实现范围：
  ```go
  func Open(ctx context.Context, dsn string) (*gorm.DB, error)
  func Migrate(dsn string, migrationsFS embed.FS) error  // 从 hub/migrations 读取
  ```
  - `gorm` 仅负责查询、事务与模型映射；DDL 仍只通过 `golang-migrate` 管理，禁止 `AutoMigrate`
  - 连接池通过底层 `sql.DB` 设置：`MaxOpenConns=20`、`MaxIdleConns=2`
  - `Migrate` 使用 `iofs` driver + `golang-migrate`
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/platform/postgres -v`
- 验收标准（集成测试）：
  - `TestOpen_PoolAliveOnRealDB`：`testcontainers` 起 PG16，`Open` 成功后通过底层 `sql.DB` 执行 `PingContext` 返回 nil
  - `TestMigrate_IsIdempotent`：连续执行两次 `Migrate`，第二次返回 `migrate.ErrNoChange` 且表数据不丢
- 建议提交：`feat(hub): postgres 连接与迁移`

## 任务 05b：平台层 Redis 客户端与 Clock

- 执行状态：已完成（2026-04-22，已验证）
- 目标：用 `go-redis/v9` 构造 Redis 客户端；提供 `clock.Clock` 接口及 Real/Fake 实现。
- 前置依赖：任务 04a、03
- 涉及文件：
  - `hub/internal/platform/redisx/redis.go`
  - `hub/internal/platform/redisx/redis_test.go`
  - `hub/internal/platform/clock/clock.go`
  - `hub/internal/platform/clock/clock_test.go`
- 实现范围：
  ```go
  // redisx
  func Open(ctx context.Context, url string) (*redis.Client, error)

  // clock
  type Clock interface{ Now() time.Time }
  type RealClock struct{}
  func (RealClock) Now() time.Time { return time.Now().UTC() }

  type FakeClock struct{ t time.Time }
  func NewFakeClock(t time.Time) *FakeClock
  func (f *FakeClock) Now() time.Time
  func (f *FakeClock) Advance(d time.Duration)
  ```
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/platform/redisx -v`
  - `cd hub && go test ./internal/platform/clock -v`
- 验收标准：
  - `TestRedisOpen_Ping` 在 testcontainers Redis 7.2 上 `Ping` 成功
  - `TestFakeClock_AdvanceMovesTime`：`Advance(1h)` 后 `Now()` 比初始值晚 1h
  - `TestRealClock_ReturnsUTC`：`RealClock{}.Now().Location() == time.UTC`
- 建议提交：`feat(hub): redis 与 clock`

## 任务 05c：平台层对象存储与加密

- 执行状态：已完成（2026-04-22，已验证）
- 目标：MinIO 客户端封装与 AES-256-GCM 加解密。
- 前置依赖：任务 04a、04c、03
- 涉及文件：
  - `hub/internal/platform/objectstore/objectstore.go`
  - `hub/internal/platform/objectstore/objectstore_test.go`
  - `hub/internal/platform/crypto/crypto.go`
  - `hub/internal/platform/crypto/crypto_test.go`
- 实现范围：
  ```go
  // objectstore
  type Client interface {
      Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
      Get(ctx context.Context, key string) (io.ReadCloser, error)
      Exists(ctx context.Context, key string) (bool, error)
  }
  func New(cfg Config) (Client, error) // 基于 minio-go/v7；确保 bucket 存在

  // crypto
  type AEAD struct{ /* 内含 cipher.AEAD */ }
  func NewAEAD(key []byte) (*AEAD, error)              // key 必须 32 字节
  func (a *AEAD) Encrypt(plaintext []byte) ([]byte, error) // 返回 nonce||ciphertext||tag
  func (a *AEAD) Decrypt(sealed []byte) ([]byte, error)
  ```
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/platform/objectstore -v`
  - `cd hub && go test ./internal/platform/crypto -v`
- 验收标准：
  - `TestPutGet_RoundTrip`：写入 `foo` key 内容 `"hello"`，`Get` 读出 bytes 完全等于 `"hello"`
  - `TestExists_TrueAfterPut_FalseForMissing`
  - `TestAEAD_RoundTrip`：随机 plaintext 32 字节，Encrypt→Decrypt 得回原文
  - `TestAEAD_TamperFailsAuth`：修改 sealed 最后 1 字节，`Decrypt` 返回 non-nil error
  - `TestNewAEAD_RejectsWrongKeySize`：16 字节 key 返回错误
- 建议提交：`feat(hub): 对象存储与 AES-GCM`

## 任务 06：Hub 用户认证（登录 + JWT）

- 目标：用户名密码登录，签发 Hub JWT。
- 前置依赖：任务 04a/c、05a
- 涉及文件：
  - `hub/migrations/001_users_and_roles.sql`
  - `hub/internal/control/auth/repository.go`
  - `hub/internal/control/auth/service.go`
  - `hub/internal/control/auth/handler.go`
  - `hub/internal/control/auth/service_test.go`
  - `hub/internal/control/auth/handler_test.go`
- DDL（`001_users_and_roles.sql`）：
  ```sql
  CREATE TABLE hub_users (
      id            UUID PRIMARY KEY,
      username      TEXT NOT NULL UNIQUE,
      password_hash TEXT NOT NULL,            -- bcrypt cost=12
      role          TEXT NOT NULL CHECK (role IN ('viewer','operator','admin')),
      created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
      updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  CREATE INDEX idx_hub_users_username ON hub_users(username);
  ```
- 实现范围：
  - `Service.Login(ctx, username, password) (accessToken, refreshToken string, err error)`
    - `accessToken` TTL 15 min；`refreshToken` TTL 7 天
    - 两者都是 HS256 JWT，claims：`sub=user_id`、`role`、`typ`（`access|refresh`）、`exp`、`iat`
    - 失败返回 `*APIError{Status:401, Code:"INVALID_CREDENTIALS"}`
  - `Service.Refresh(ctx, refreshToken) (accessToken string, err error)`
  - Handler：`POST /api/hub/v1/auth/login`、`POST /api/hub/v1/auth/refresh`
    - 请求：`{"username":"x","password":"y"}`
    - 响应：`{"data":{"access_token":"...","refresh_token":"...","expires_in":900,"role":"admin"}}`
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/control/auth -v`
- 验收标准：
  - `TestLogin_ReturnsJWTWithRoleClaim`：登录成功后解码 access token，`claims["role"]=="admin"`、`claims["typ"]=="access"`
  - `TestLogin_EmptyUsername_Returns400`：空字段返回 HTTP 400，`error.code=="VALIDATION_ERROR"`
  - `TestLogin_WrongPassword_Returns401`
  - `TestRefresh_RotatesAccess`：`access_token_new != access_token_old`，`refresh_token` 不变
  - `TestLogin_DoesNotLeakPasswordInLogs`：以 `slog.Handler` 抓取输出，输出不得包含原始 password 字符串
- 建议提交：`feat(hub): 用户认证与 jwt`

## 任务 07：RBAC 中间件

- 目标：根据 ctx 中的 `role` 校验请求。
- 前置依赖：任务 06
- 涉及文件：
  - `hub/internal/control/rbac/rbac.go`
  - `hub/internal/control/rbac/middleware.go`
  - `hub/internal/control/rbac/rbac_test.go`
- 实现范围：
  ```go
  type Role string
  const (RoleViewer Role = "viewer"; RoleOperator Role = "operator"; RoleAdmin Role = "admin")

  func RequireRole(min Role) gin.HandlerFunc
  // ViewerRank=1, OperatorRank=2, AdminRank=3；ctx 中无角色或低于 min 返回 403 FORBIDDEN
  ```
- 受保护矩阵（必须在测试中覆盖）：
  | 路由前缀 | 最低角色 |
  |---|---|
  | 所有 `GET /api/hub/v1/...` | viewer |
  | 所有写方法、含 `/actions/` | operator |
  | `POST /api/hub/v1/backtests/*/publish/live` | admin |
  | `DELETE /api/hub/v1/bots/{id}` | admin |
- 验证命令：
  - `cd hub && go test ./internal/control/rbac -v`
- 验收标准：
  - `TestRequireRole_AllowsAtOrAbove`：`RequireRole(operator)` 接受 operator/admin，返回 200；拒绝 viewer，返回 403 且 `error.code=="FORBIDDEN"`
  - `TestRequireRole_NoRoleInCtx_Returns401`：ctx 不含角色 → 401 `UNAUTHENTICATED`
  - `TestMatrix_LivePublishAdminOnly`：operator 请求 live 发布路由返回 403
- 建议提交：`feat(hub): rbac 中间件`

## 任务 08：幂等存储与中间件

- 目标：为关键写 API 提供 `Idempotency-Key` 支持。
- 前置依赖：任务 04c、05a、06
- 涉及文件：
  - `hub/migrations/002_idempotency_and_audit.sql`（含幂等表部分）
  - `hub/internal/control/idempotency/store.go`
  - `hub/internal/control/idempotency/middleware.go`
  - `hub/internal/control/idempotency/store_test.go`
  - `hub/internal/control/idempotency/middleware_test.go`
- DDL（本任务只建幂等部分，审计表在任务 09）：
  ```sql
  CREATE TABLE idempotency_keys (
      scope           TEXT NOT NULL,
      idem_key        TEXT NOT NULL,
      request_hash    BYTEA NOT NULL,         -- sha256(canonical_request_json)
      response_status INTEGER NOT NULL,
      response_body   BYTEA NOT NULL,
      resource_id     UUID,
      expires_at      TIMESTAMPTZ NOT NULL,
      created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
      PRIMARY KEY (scope, idem_key)
  );
  CREATE INDEX idx_idempotency_keys_expires_at ON idempotency_keys(expires_at);
  ```
- 实现范围：
  - `request_hash` 算法：`sha256(method + "\n" + path + "\n" + canonical_json(body))`；`canonical_json` 按 key 字典序 marshal
  - 默认过期 24h（可通过 `WithTTL(opt)` 覆盖）
  - Middleware 行为：
    - 无 `Idempotency-Key` 头：直接 `409 IDEMPOTENCY_KEY_REQUIRED`（仅针对注册时声明为需要的路由）
    - 同 key + 同 hash：直接返回缓存的 `response_status/body`
    - 同 key + 不同 hash：`409 IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_PAYLOAD`
    - 新 key：执行下游 handler，并把 status/body 写回表
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/control/idempotency -v`
- 验收标准：
  - `TestMiddleware_MissingKey_Returns409`：带 `required=true` 注册且无头部 → 409 `IDEMPOTENCY_KEY_REQUIRED`
  - `TestMiddleware_SameKey_SameHash_ReturnsCachedBody`：下游 handler 只被调用 1 次；第二次调用直接拿缓存字节
  - `TestMiddleware_SameKey_DiffHash_Returns409`：返回 `error.code=="IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_PAYLOAD"`
  - `TestStore_GCExpired`：手动设 `expires_at=now()-1m`，`GC()` 后该行消失
- 建议提交：`feat(hub): 幂等存储与中间件`

## 任务 09：审计链服务

- 目标：落地 append-only 审计链（`prev_hash` → `entry_hash`）。
- 前置依赖：任务 05c、08
- 涉及文件：
  - `hub/migrations/002_idempotency_and_audit.sql`（审计表部分）
  - `hub/internal/control/audit/service.go`
  - `hub/internal/control/audit/service_test.go`
- DDL（追加到 `002_...sql`）：
  ```sql
  CREATE TABLE audit_logs (
      id               UUID PRIMARY KEY,
      actor_id         UUID,
      action           TEXT NOT NULL,
      target_type      TEXT NOT NULL,
      target_id        TEXT,
      idempotency_key  TEXT,
      request_hash     BYTEA NOT NULL,
      result_hash      BYTEA NOT NULL,
      prev_hash        BYTEA NOT NULL,
      entry_hash       BYTEA NOT NULL,
      before_ref       TEXT,                  -- S3 key
      after_ref        TEXT,                  -- S3 key
      created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  CREATE INDEX idx_audit_logs_target ON audit_logs(target_type, target_id, created_at DESC);
  CREATE INDEX idx_audit_logs_actor ON audit_logs(actor_id, created_at DESC);
  ```
- 实现范围：
  ```go
  type Event struct {
      ActorID, TargetID      string
      Action, TargetType     string
      IdempotencyKey         string
      RequestJSON, ResultJSON []byte
      BeforeJSON, AfterJSON   []byte     // 大对象；服务内判断超过 8 KiB 转 S3，保存 before_ref/after_ref
  }
  func (s *Service) Append(ctx context.Context, ev Event) (entryHash []byte, err error)
  ```
  - `entry_hash = sha256(prev_hash || request_hash || result_hash || action || target_id)`
  - `prev_hash` 从 `SELECT entry_hash ORDER BY created_at DESC LIMIT 1 FOR UPDATE`，表空时为 32 字节零值
  - 超过 8 KiB 的 `before/after` 写入 S3：`audit/{yyyy}/{mm}/{audit_id}.before.json`、`...after.json`，表中保留 key
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/control/audit -v`
- 验收标准：
  - `TestAppend_LinksPrevEntry`：连续 append 2 次后，第 2 条 `prev_hash` 精确等于第 1 条 `entry_hash`
  - `TestAppend_ComputesEntryHashDeterministic`：相同输入两次调用返回相同 `entry_hash`（同一 prev）
  - `TestAppend_LargeBeforeOffloadsToS3`：`before` 负载 20 KiB 时，表中 `before_ref` 非空且 S3 `Exists(before_ref) == true`，表中 `before` 不存 JSON 明文
  - `TestAppend_TamperBreaksChain`：直接改库中某条 `entry_hash` 后，`Verify()` 返回第一处不匹配的行号
- 建议提交：`feat(hub): 审计链服务`

## 任务 10：Bot 注册表与凭据加密存储

- 目标：落地 `bots` 与 `bot_credentials` 表；注册 Bot 时凭据经 `AEAD.Encrypt` 后入库。
- 前置依赖：任务 05c、06、09
- 涉及文件：
  - `hub/migrations/003_bots_and_credentials.sql`
  - `hub/internal/bots/repository.go`
  - `hub/internal/bots/service.go`
  - `hub/internal/bots/handler.go`
  - `hub/internal/bots/service_test.go`
- DDL（`003_bots_and_credentials.sql`）：
  ```sql
  CREATE TABLE bot_credentials (
      id             UUID PRIMARY KEY,
      username_enc   BYTEA NOT NULL,
      password_enc   BYTEA NOT NULL,
      ws_token_enc   BYTEA NOT NULL,
      dek_wrapped    BYTEA NOT NULL,
      nonce          BYTEA NOT NULL,
      key_version    INTEGER NOT NULL DEFAULT 1,
      created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
      updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
  );

  CREATE TABLE bots (
      id                  UUID PRIMARY KEY,
      name                TEXT NOT NULL UNIQUE,
      mode                TEXT NOT NULL CHECK (mode IN ('trade_dry','trade_live','backtest_worker')),
      base_url            TEXT NOT NULL,
      ws_base_url         TEXT NOT NULL,
      credential_id       UUID NOT NULL REFERENCES bot_credentials(id),
      running_launch_ref  TEXT,
      state               TEXT NOT NULL DEFAULT 'offline' CHECK (state IN ('online','degraded','offline','auth_expired')),
      api_version         TEXT,
      version             TEXT,
      force_entry_on      BOOLEAN NOT NULL DEFAULT false,
      freqai_enabled      BOOLEAN NOT NULL DEFAULT false,
      created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
      updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  CREATE INDEX idx_bots_state ON bots(state);
  CREATE INDEX idx_bots_mode ON bots(mode);
  ```
- 实现范围：
  ```go
  type Bot struct {
      ID            uuid.UUID
      Name          string
      Mode          string
      BaseURL       string
      WSBaseURL     string
      CredentialID  uuid.UUID
      State         string
      APIVersion    string
      Version       string
      ForceEntryOn  bool
      FreqAIEnabled bool
  }

  type RegisterInput struct {
      Name, BaseURL, WSBaseURL, Mode string
      Username, Password, WSToken    string // 明文，仅用作入口
  }

  func (s *Service) Register(ctx context.Context, in RegisterInput) (*Bot, error)
  func (s *Service) Get(ctx context.Context, id uuid.UUID) (*Bot, error)
  func (s *Service) List(ctx context.Context) ([]*Bot, error)
  func (s *Service) GetDecryptedCredentials(ctx context.Context, botID uuid.UUID) (username, password, wsToken string, err error)
  ```
  - `Register` 生成独立 DEK（32 字节随机），用 KEK 包裹存 `dek_wrapped`；`nonce` 12 字节随机
  - Handler：`POST /api/hub/v1/bots`，请求 `{name, base_url, ws_base_url, mode, credentials: {username, password, ws_token}}`，响应 `{data: {id, name, mode, state}}`；**不返回任何凭据字段**
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/bots -run TestRegister -v`
- 验收标准：
  - `TestRegister_PersistsEncryptedCreds`：入库后 `bots` 表 `credential_id` 非空；`bot_credentials.password_enc != []byte("plaintext")`；用 AEAD 解密能得回原 password
  - `TestRegister_HandlerResponseHasNoSecret`：响应 JSON 用 `jsonpath` 断言不存在 `credentials`、`password`、`ws_token` 任一字段
  - `TestList_DoesNotJoinCredentials`：SQL 中不包含 `bot_credentials`（可用 pg_stat_statements 或在 Repository 加计数断言）
  - `TestGetDecryptedCredentials_RoundTrip`：对注册后的 bot，解密得到的 username/password/ws_token 与注册入参相同
- 建议提交：`feat(hub): bot 注册表与加密凭据`

## 任务 10b：Bot CRUD Handler 与 Actions 端点

- 目标：补齐设计文档 §6.3 中 Bot 管理与操作端点的 handler 层。
- 前置依赖：任务 10、07、12（Actions 需要 FreqtradeClient）
- 涉及文件：
  - `hub/internal/bots/handler.go`（追加 CRUD + Actions）
  - `hub/internal/bots/handler_test.go`
  - `hub/internal/bots/service.go`（追加 Update/Delete/Actions 方法）
- 端点与契约：

  | 方法 | 路径 | 最低角色 | 说明 |
  |---|---|---|---|
  | GET | `/api/hub/v1/bots/{id}` | viewer | 返回单个 bot 详情（不含凭据） |
  | PATCH | `/api/hub/v1/bots/{id}` | operator | 仅允许修改 `name`、`base_url`、`ws_base_url` |
  | DELETE | `/api/hub/v1/bots/{id}` | admin | 软删除或硬删除（无 open deployment 时） |
  | POST | `/api/hub/v1/bots/{id}/actions/start` | operator | 代理 `POST /api/v1/start` |
  | POST | `/api/hub/v1/bots/{id}/actions/stop` | operator | 代理 `POST /api/v1/stop` |
  | POST | `/api/hub/v1/bots/{id}/actions/pause` | operator | 代理 `POST /api/v1/stopbuy` |
  | POST | `/api/hub/v1/bots/{id}/actions/reload-config` | operator | 代理 `POST /api/v1/reload_config` |
  | GET | `/api/hub/v1/bots/{id}/candles` | viewer | 代理 `GET /api/v1/pair_candles`，参数 `pair`、`timeframe`、`limit` |

- 实现范围：
  ```go
  func (s *Service) Update(ctx context.Context, id uuid.UUID, patch BotPatch) (*Bot, error)
  func (s *Service) Delete(ctx context.Context, id uuid.UUID) error
  // Delete 前检查：无 active deployment（status != completed/failed）→ 否则返回 *APIError{Status:409, Code:"BOT_HAS_ACTIVE_DEPLOYMENTS"}
  func (s *Service) ProxyAction(ctx context.Context, botID uuid.UUID, action string) error
  // action ∈ {"start","stop","pause","reload-config"}；其他 → *APIError{Status:400, Code:"UNKNOWN_ACTION"}
  ```
  - Actions handler 内部调用 `FreqtradeClient` 对应方法（需在 12 中暴露 `Start/Stop/StopBuy/ReloadConfig`）
  - Candles handler 直接代理 `FreqtradeClient.PairCandles`
  - PATCH 只允许更新 `name`、`base_url`、`ws_base_url`；其他字段返回 `VALIDATION_ERROR`
  - DELETE 写审计链
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/bots -run TestBotCRUDAndActions -v`
- 验收标准：
  - `TestGetBot_Returns200WithoutCredentials`：响应 JSON 精确包含 `id`、`name`、`mode`、`state`；不包含 `credential_id`、`base_url`、`password`
  - `TestPatchBot_UpdatesName`：PATCH `{name:"new-name"}` 后 `GET` 返回 `name=="new-name"`
  - `TestPatchBot_RejectsUnknownField`：PATCH `{mode:"trade_live"}` → 400 `VALIDATION_ERROR`
  - `TestDeleteBot_WithActiveDeployment_Returns409`：存在 `status=claimed` 的 deployment → 409 `BOT_HAS_ACTIVE_DEPLOYMENTS`
  - `TestDeleteBot_WritesAudit`：成功删除后 `audit_logs` 新增 1 行，`action=="bot.delete"`
  - `TestActionStart_ProxiesToUpstream`：fake freqtrade 收到 `POST /api/v1/start`
  - `TestActionUnknown_Returns400`：`POST .../actions/fly` → 400 `UNKNOWN_ACTION`
  - `TestCandles_ProxiesParams`：请求 `?pair=BTC/USDT&timeframe=5m&limit=100`，fake freqtrade 收到相同参数
- 建议提交：`feat(hub): bot CRUD 与 actions 端点`

## 任务 11：Bot 会话与上游 JWT 刷新

- 目标：维护每 bot 的 `BotSession`（内存），在 access token 剩余 < 60s 时自动刷新。
- 前置依赖：任务 10、05b
- 涉及文件：
  - `hub/internal/bots/session_store.go`
  - `hub/internal/bots/session_store_test.go`
- 实现范围：
  ```go
  type Session struct {
      AccessToken  string
      RefreshToken string
      ExpiresAt    time.Time
      RefreshedAt  time.Time
  }

  type SessionStore struct { /* 内存 map + sync.Mutex + clock + freqtradeLogin/Refresh 回调 */ }

  func (s *SessionStore) Get(ctx context.Context, botID uuid.UUID) (*Session, error)
  // Get 逻辑：
  //   1. 无记录 → 调用 login，返回新 session
  //   2. 有记录且 clock.Now() < ExpiresAt - 60s → 直接返回
  //   3. 否则调用 refresh；refresh 失败 → 调用 login 一次；再失败 → 返回 *APIError{Status:502, Code:"BOT_AUTH_EXPIRED"}
  func (s *SessionStore) Invalidate(botID uuid.UUID)
  ```
  - 所有 session 只在内存；进程重启即丢弃
- 验证命令：
  - `cd hub && go test ./internal/bots -run TestSession -v`
- 验收标准：
  - `TestSession_NoRecord_CallsLoginOnce`：首次 `Get` 触发 1 次 fake login 调用，session 被缓存
  - `TestSession_NotExpired_ReturnsCached`：`FakeClock.Advance(14m)` 后 `Get` 不触发新 login/refresh
  - `TestSession_NearExpiry_RefreshesWithoutLogin`：`FakeClock.Advance(14m+10s)` 后 `Get` 只触发 refresh，不触发 login
  - `TestSession_RefreshFail_FallbackLogin`：refresh 返回 401 时触发 1 次 login；登录成功则返回新 session
  - `TestSession_BothFail_ReturnsBotAuthExpired`：refresh 与 login 均 401 时返回 `*APIError` 且 `Code=="BOT_AUTH_EXPIRED"`
- 建议提交：`feat(hub): bot session 与 token 刷新`

## 任务 12a：Freqtrade 客户端基础与 Auth 方法

- 目标：创建 `FreqtradeClient` 骨架，实现 Login/Refresh 与通用错误映射。
- 前置依赖：任务 11
- 涉及文件：
  - `hub/internal/bots/freqtrade_client.go`
  - `hub/internal/bots/freqtrade_client_test.go`
  - `hub/test/fixtures/freqtrade/token_login_ok.json`
- 实现范围：
  ```go
  type FreqtradeClient struct { /* httpClient、baseURL、sessionGetter */ }

  func NewFreqtradeClient(baseURL string, sessions *SessionStore, httpClient *http.Client) *FreqtradeClient
  // 所有方法自动带 ctx 超时 5s，自动带 Bearer access_token

  func (c *FreqtradeClient) Login(ctx context.Context, username, password string) (access, refresh string, expiresAt time.Time, err error)
  func (c *FreqtradeClient) Refresh(ctx context.Context, refreshToken string) (access string, expiresAt time.Time, err error)

  // 通用内部方法
  func (c *FreqtradeClient) doGet(ctx context.Context, botID uuid.UUID, path string, out any) error
  func (c *FreqtradeClient) doPost(ctx context.Context, botID uuid.UUID, path string, body, out any) error
  // 非 2xx 响应映射：401→*APIError{Code:"BOT_AUTH_EXPIRED"}，其他→*APIError{Code:"UPSTREAM_ERROR", Details:{upstream_status:N}}
  ```
  - `Login` 访问 `POST /api/v1/token/login`
  - `expiresAt` 从响应 JWT `exp` 解出；若 JWT 不含 `exp`，回退为 `now + 10m`
  - 实现**不得**引用 `/commands`、`/strategies`、`/available_pairs`、`/pair_history`（通过 `grep` 检查）
- 验证命令：
  - `cd hub && go test ./internal/bots -run TestFreqtradeClientAuth -v`
- 验收标准：
  - `TestFreqtradeClient_LoginReturnsParsedTokens`：fake server 返回 `token_login_ok.json`，断言 `access != ""`、`expiresAt > now`
  - `TestFreqtradeClient_Returns401AsBotAuthExpired`：fake server 返回 401，方法返回 `*APIError{Code:"BOT_AUTH_EXPIRED"}`
  - `TestFreqtradeClient_UsesBearerToken`：fake server 断言请求头 `Authorization=="Bearer <token>"`
  - `TestFreqtradeClient_CtxTimeoutPropagates`：超时 1s 的 ctx 下，slow server（响应 2s）返回 `context.DeadlineExceeded`
  - `TestFreqtradeClient_DoesNotReferenceForbiddenEndpoints`：`grep -rE "/api/v1/(commands|strategies|available_pairs|pair_history)" hub/internal/bots/` 返回 0 行
- 建议提交：`feat(hub): freqtrade 客户端基础与 auth`

## 任务 12b：Freqtrade 客户端只读监控方法

- 目标：在 12a 骨架上补齐所有设计文档 §6.1 标为"已验证"的只读端点 + 条件能力操作端点。
- 前置依赖：任务 12a
- 涉及文件：
  - `hub/internal/bots/freqtrade_client.go`（追加方法）
  - `hub/internal/bots/freqtrade_client_test.go`（追加测试）
  - `hub/test/fixtures/freqtrade/status_ok.json`
  - `hub/test/fixtures/freqtrade/profit_ok.json`
  - `hub/test/fixtures/freqtrade/locks_ok.json`
  - `hub/test/fixtures/freqtrade/count_ok.json`
  - `hub/test/fixtures/freqtrade/show_config_ok.json`
  - `hub/test/fixtures/freqtrade/version_ok.json`
  - `hub/test/fixtures/freqtrade/pair_candles_ok.json`
  - `hub/test/fixtures/freqtrade/health_ok.json`
- 实现范围：
  ```go
  // 只读方法——基于 12a 的 doGet
  func (c *FreqtradeClient) Version(ctx context.Context, botID uuid.UUID) (VersionResp, error)
  func (c *FreqtradeClient) Health(ctx context.Context, botID uuid.UUID) (HealthResp, error)
  func (c *FreqtradeClient) ShowConfig(ctx context.Context, botID uuid.UUID) (ShowConfigResp, error)
  func (c *FreqtradeClient) Status(ctx context.Context, botID uuid.UUID) ([]TradeStatus, error)
  func (c *FreqtradeClient) Count(ctx context.Context, botID uuid.UUID) (CountResp, error)
  func (c *FreqtradeClient) Locks(ctx context.Context, botID uuid.UUID) (LocksResp, error)
  func (c *FreqtradeClient) Profit(ctx context.Context, botID uuid.UUID) (ProfitResp, error)
  func (c *FreqtradeClient) PairCandles(ctx context.Context, botID uuid.UUID, pair, timeframe string, limit int) (PairCandlesResp, error)

  // 条件能力操作方法——基于 12a 的 doPost
  func (c *FreqtradeClient) Start(ctx context.Context, botID uuid.UUID) error
  func (c *FreqtradeClient) Stop(ctx context.Context, botID uuid.UUID) error
  func (c *FreqtradeClient) StopBuy(ctx context.Context, botID uuid.UUID) error
  func (c *FreqtradeClient) ReloadConfig(ctx context.Context, botID uuid.UUID) error
  ```
  - 每个方法对应一个 fixture JSON 文件
  - 所有响应类型为导出 struct；JSON tag snake_case
  - 响应类型仅包含设计文档 §6.1 已验证字段，不暴露上游未文档化字段
- 验证命令：
  - `cd hub && go test ./internal/bots -run TestFreqtradeClientMonitor -v`
- 验收标准：
  - `TestFreqtradeClient_StatusReturnsParsedTrades`：用 `httptest.NewServer` 返回 `status_ok.json`，断言 `[]TradeStatus` 长度 >= 1 且首元素 `Pair != ""`
  - `TestFreqtradeClient_ProfitReturnsParsedFields`：断言 `ProfitResp.ProfitAllCoin` 非零
  - `TestFreqtradeClient_ShowConfigContainsRunMode`：`ShowConfigResp.RunMode != ""`
  - `TestFreqtradeClient_StartCallsCorrectEndpoint`：fake server 断言收到 `POST /api/v1/start`
  - `TestFreqtradeClient_UpstreamError_MapsToAPIError`：fake server 返回 500，方法返回 `*APIError{Code:"UPSTREAM_ERROR"}`，`Details["upstream_status"]==500`
- 建议提交：`feat(hub): freqtrade 客户端只读监控方法`

## 任务 13a：单 Bot 监控 REST 端点

- 目标：提供单 Bot 级别的只读监控接口（status/count/profit/locks）。
- 前置依赖：任务 07、10、12b
- 涉及文件：
  - `hub/internal/api/router.go`
  - `hub/internal/api/bots_handler.go`
  - `hub/internal/api/bots_handler_test.go`
- 端点与契约：

  | 方法 | 路径 | 最低角色 | 响应 `data` 结构 |
  |---|---|---|---|
  | GET | `/api/hub/v1/bots` | viewer | `[{id, name, mode, state, version, api_version, last_ping_at, force_entry_on, freqai_enabled}]` |
  | GET | `/api/hub/v1/bots/{id}/status` | viewer | `[{trade_id, pair, amount, open_rate, profit_ratio, enter_tag, open_date}]` |
  | GET | `/api/hub/v1/bots/{id}/count` | viewer | `{current, max, total_stake}` |
  | GET | `/api/hub/v1/bots/{id}/profit` | viewer | `{profit_closed_coin, profit_closed_percent, profit_all_coin, profit_all_percent, trade_count}` |
  | GET | `/api/hub/v1/bots/{id}/locks` | viewer | `{locks: [{pair, reason, lock_end}]}` |

- 实现范围：
  - Router：`gin.Engine`，挂 `gin.Recovery()`、`RequestIDMiddleware`、`auth.JWT`、`rbac.RequireRole(viewer)`
  - Handler 内部直接调用 `FreqtradeClient`；上游错误通过 `httpx.WriteError` 映射
- 验证命令：
  - `cd hub && go test ./internal/api -run TestBots -v`
- 验收标准：
  - `TestListBots_Returns200WithFields`：响应 `data[0]` 具备 `id/name/mode/state` 字段，且不包含 `credential_id`、`base_url`
  - `TestGetBotStatus_Unauthenticated_Returns401`：无 JWT 头 → 401 `UNAUTHENTICATED`
  - `TestGetBotStatus_UpstreamDown_MapsToUpstreamError`：fake freqtrade 关闭端口 → 502 `UPSTREAM_ERROR`，`details.upstream_status` 存在
- 建议提交：`feat(hub): 单 bot 监控端点`

## 任务 13b：聚合监控 REST 端点

- 目标：提供跨 Bot 的聚合统计端点。
- 前置依赖：任务 13a
- 涉及文件：
  - `hub/internal/api/aggregate_handler.go`
  - `hub/internal/api/aggregate_handler_test.go`
- 端点与契约：

  | 方法 | 路径 | 最低角色 | 响应 `data` 结构 |
  |---|---|---|---|
  | GET | `/api/hub/v1/aggregate/open-trades` | viewer | `{total, by_bot: [{bot_id, open_trades}]}` |
  | GET | `/api/hub/v1/aggregate/profit` | viewer | `{total_profit_pct, by_bot: [{bot_id, profit_pct}]}` |

- 实现范围：
  - 并发调用多个 bot（`errgroup`），单 bot 失败不影响整体，但在 `by_bot[i]` 中写 `error: {code}`
- 验证命令：
  - `cd hub && go test ./internal/api -run TestAggregate -v`
- 验收标准：
  - `TestAggregateOpenTrades_MergesPerBot`：2 个 bot 分别返回 3 与 5，`data.total==8`，`by_bot` 长度 2
  - `TestAggregateProfit_OneBotFail_StillReturnsOthers`：1 个 bot 502，响应 200，`by_bot[failed].error.code=="UPSTREAM_ERROR"`
  - `TestAggregateOpenTrades_NoBots_ReturnsZero`：无注册 bot 时 `data.total==0`、`by_bot` 为空数组
- 建议提交：`feat(hub): 聚合监控端点`

## 任务 13c：Gateway 服务组装与 graceful shutdown

- 目标：将所有平台层与业务层组件通过依赖注入串联到 `cmd/gateway/main.go`，使 Gateway 可真正启动并服务请求。
- 前置依赖：任务 04a/b/c、05a/b/c、06、07、08、09、10、13a、13b
- 涉及文件：
  - `hub/cmd/gateway/main.go`（改写 stub 为完整启动逻辑）
  - `hub/cmd/gateway/main_test.go`（改写）
- 实现范围：
  ```go
  func main() {
      // 1. config.Load()
      // 2. logging.New()
      // 3. postgres.Open() + postgres.Migrate()
      // 4. redisx.Open()
      // 5. objectstore.New()
      // 6. crypto.NewAEAD(masterKey)
      // 7. clock.RealClock{}
      // 8. 构造所有 Service（auth, rbac, idempotency, audit, bots, sessions, freqtradeClient, runtimeconfig, events, ...）
      // 9. 构造 gin.Engine，挂载所有路由组：
      //    - /api/hub/v1/auth/*        (任务 06)
      //    - /api/hub/v1/bots/*        (任务 10, 10b, 13a)
      //    - /api/hub/v1/aggregate/*   (任务 13b)
      //    - /api/hub/v1/ws            (任务 15b)
      //    - /api/hub/internal/v1/*    (任务 21a/b)
      //    - 其余端点按里程碑逐步追加
      // 10. http.Server{Addr: cfg.HTTPAddr, Handler: router}
      // 11. 监听 SIGINT/SIGTERM → ctx cancel → server.Shutdown(30s)
  }
  ```
  - 启动时打印 `slog.Info("hub-gateway started", "addr", cfg.HTTPAddr)`
  - Shutdown 时打印 `slog.Info("hub-gateway stopping")`
  - 所有依赖通过构造函数显式传递，禁用全局变量
- 验证命令：
  - `cd hub && go build ./cmd/gateway`
  - `cd hub && go test ./cmd/gateway -run TestGatewayStartsAndResponds -v`
- 验收标准：
  - `TestGatewayStartsAndResponds`：在 testcontainers 环境中启动 Gateway 进程，`GET /api/hub/v1/bots` 返回 200（空列表），`Content-Type==application/json`
  - `TestGatewayGracefulShutdown`：发送 `SIGTERM` 后进程在 **5s 内**退出，退出码 0
  - `TestGateway_MissingDBURL_FailsFast`：不设 `HUB_DB_URL` 时进程退出码非 0，stderr 包含 `CONFIG_INVALID`
- 建议提交：`feat(hub): gateway 服务组装与 graceful shutdown`

## 任务 14：Bot Owner Lease

- 目标：Redis `SET NX EX` 保证每 `bot_id` 同时最多一个 Gateway 副本持有 owner 锁。
- 前置依赖：任务 05b、10
- 涉及文件：
  - `hub/internal/events/lease.go`
  - `hub/internal/events/lease_test.go`
- 实现范围：
  ```go
  type Lease struct {
      BotID    uuid.UUID
      OwnerID  string    // 本进程 GatewayID
      Until    time.Time
  }

  type Manager struct { /* redis + clock + keyPrefix="hub:bot-owner:" */ }
  func (m *Manager) Acquire(ctx context.Context, botID uuid.UUID) (*Lease, bool, error)
  // 内部 SET NX EX 30s；成功返回 Lease 与 true；已有 owner 返回 nil,false,nil
  func (m *Manager) Renew(ctx context.Context, lease *Lease) error
  // Lua 脚本判断 value==ownerID 才续 30s；否则返回 ErrLeaseLost
  func (m *Manager) Release(ctx context.Context, lease *Lease) error
  // Lua 脚本判断 value==ownerID 才 DEL
  ```
  - 续租推荐每 10s 一次（由调用方 goroutine 负责）
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/events -run TestLease -v`
- 验收标准：
  - `TestLease_AcquireExclusive`：2 个不同 OwnerID 并发调用 Acquire，同 bot 只有 1 个返回 `ok==true`
  - `TestLease_RenewKeepsOwnership`：Acquire 后 `Renew` 返回 nil；`TTL` 被重置为 30s
  - `TestLease_RenewFailsAfterExpiry`：`FakeClock.Advance(31s)` + Redis TTL 已过 → 其他 Owner `Acquire` 成功；原 Owner `Renew` 返回 `ErrLeaseLost`
  - `TestLease_ReleaseOnlyOwnCanDelete`：另一个 OwnerID 调 `Release` 不影响已存在的锁
- 建议提交：`feat(hub): bot owner lease`

## 任务 15a：上游事件 → Redis Stream

- 目标：Owner 节点将来自 Freqtrade `/api/v1/message/ws` 的事件写入 `hub:bot-events:{bot_id}` Stream；分配单调递增 `event_seq`。
- 前置依赖：任务 14、12
- 涉及文件：
  - `hub/internal/events/stream.go`
  - `hub/internal/events/seq.go`
  - `hub/internal/events/stream_test.go`
- Stream 消息结构（XADD 的 field-value 对）：
  | field | 值 |
  |---|---|
  | `event_id` | uuid |
  | `event_seq` | int64，来自 `INCR hub:bot-seq:{bot_id}` |
  | `type` | `entry|exit|entry_fill|exit_fill|entry_cancel|exit_cancel|new_candle|whitelist|analyzed_df` |
  | `ts` | ISO8601 UTC |
  | `payload` | JSON 字符串 |
- 实现范围：
  ```go
  type Event struct {
      BotID    uuid.UUID
      Type     string
      Payload  []byte
      TS       time.Time
  }
  type Publisher struct { /* redis + clock */ }
  func (p *Publisher) Publish(ctx context.Context, ev Event) (eventID uuid.UUID, seq int64, err error)
  // 内部：1) INCR seq；2) XADD MAXLEN ~ 10000
  ```
  - 每个 Stream 保留最近 ~10000 条（`XADD ... MAXLEN ~ 10000`）
  - 若调用方未 Acquire lease 即调用 Publish，Publish 不强校验；由上层保证
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/events -run TestStreamPublisher -v`
- 验收标准：
  - `TestPublish_AssignsMonotonicSeq`：连续 3 次 publish 同 bot，seq 依次 1、2、3
  - `TestPublish_WritesAllFields`：`XRANGE` 读出的条目含 `event_id`、`event_seq`、`type`、`ts`、`payload` 5 个 field
  - `TestPublish_TrimMaxLen`：连续 publish 10050 条后，`XLEN` 在 [10000, 10100] 区间
- 建议提交：`feat(hub): 上游事件 redis stream`

## 任务 15b：下游 WebSocket Hub 扇出与重连补齐

- 目标：下游浏览器连接 `/api/hub/v1/ws` 后，本机 Gateway 从 Stream 消费并按 `bot_id` 订阅扇出；支持 `last_seq` 重连补齐。
- 前置依赖：任务 15a、13
- 涉及文件：
  - `hub/internal/api/ws_hub.go`
  - `hub/internal/api/ws_hub_test.go`
  - `hub/internal/api/ws_handler.go`
- 下行消息 envelope（见 §4.7）：
  ```json
  {"type":"entry","bot_id":"...","event_id":"...","event_seq":42,"ts":"...","data":{...}}
  ```
- 订阅协议（上行）：
  ```json
  {"type":"subscribe","bot_ids":["uuid-a","uuid-b"],"last_seq":{"uuid-a":41}}
  ```
- 实现范围：
  - 每个 Gateway 进程启动一个 `StreamConsumer`，对已知 bot 跑 `XREAD BLOCK 5000 STREAMS ...`
  - `Hub` 维护 `map[botID]map[*conn]subscriber`
  - 新客户端订阅时：若提供 `last_seq[bot_id]`，先用 `XRANGE` 从 `last_seq+1` 回放直至当前 Stream 末尾，再进入实时推送
  - 客户端本地按 `(bot_id, event_seq)` 去重，服务端也按相同键过滤最近 N=128 条避免 XREAD 重连时重发
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/api -run TestWSHub -v`
- 验收标准：
  - `TestWSHub_NewClientReceivesLiveEvents`：订阅后 Publisher publish 1 条，客户端 1s 内收到且 `event_seq==1`
  - `TestWSHub_LastSeqReplays`：Publisher 先 publish 3 条（seq 1/2/3），然后客户端以 `last_seq:{bot:1}` 订阅，必须收到 seq 2 与 3 两条，顺序严格递增
  - `TestWSHub_Dedup_SameSeqNotSentTwice`：人为将同 seq 重放，客户端只收到一次（使用计数断言）
  - `TestWSHub_OnlySubscribedBotIDs`：订阅 `bot_a`，publish 给 `bot_b` 的消息不会被送到此客户端
- 建议提交：`feat(hub): 下游 ws hub 扇出`

## 任务 16：运行参数白名单编辑器后端

- 目标：把运行参数修改严格限制在官方 schema 定义的配置层字段，拒绝策略 Python 代码字段。
- 前置依赖：任务 04c、13
- 涉及文件：
  - `hub/internal/runtimeconfig/schema_whitelist.go`
  - `hub/internal/runtimeconfig/service.go`
  - `hub/internal/runtimeconfig/handler.go`
  - `hub/internal/runtimeconfig/service_test.go`
- 白名单字段清单（按设计文档 §5.3.2）：
  - 顶层：`timeframe`、`minimal_roi`、`stoploss`、`use_exit_signal`、`exit_profit_only`、`ignore_roi_if_entry_signal`、`unfilledtimeout`、`max_open_trades`、`order_types`、`order_time_in_force`、`pairlists`
  - 交易所子对象：`exchange.pair_whitelist`、`exchange.pair_blacklist`
  - **其他字段全部拒绝**，包括但不限于：`informative_pairs`、`populate_*`、`custom_*`、`freqai.*`、`strategy`、`dry_run`
- 实现范围：
  ```go
  var AllowedPaths = map[string]struct{}{
      "timeframe": {}, "minimal_roi": {}, "stoploss": {},
      "use_exit_signal": {}, "exit_profit_only": {}, "ignore_roi_if_entry_signal": {},
      "unfilledtimeout": {}, "max_open_trades": {},
      "order_types": {}, "order_time_in_force": {}, "pairlists": {},
      "exchange.pair_whitelist": {}, "exchange.pair_blacklist": {},
  }

  type Patch struct {
      Path  string          `json:"path"`  // e.g. "minimal_roi"
      Value json.RawMessage `json:"value"`
  }

  type DiffEntry struct {
      Path     string
      Before   json.RawMessage
      After    json.RawMessage
  }

  func Validate(patches []Patch) error
  func Diff(before, after map[string]any) []DiffEntry
  ```
  - `Validate` 对任意 `path` 不在 `AllowedPaths` 直接返回 `*APIError{Status:400, Code:"VALIDATION_ERROR", Details:{field, reason:"not_in_whitelist"}}`
  - Handler：`PUT /api/hub/v1/bots/{id}/config/runtime`，请求 `{patches:[{path,value},...]}`，响应 `{data:{diff:[...], config_ref:"s3://..."}}`
- 验证命令：
  - `cd hub && go test ./internal/runtimeconfig -v`
- 验收标准：
  - `TestValidate_RejectsInformativePairs`：路径 `informative_pairs` 返回 `VALIDATION_ERROR`
  - `TestValidate_RejectsFreqAI`：路径 `freqai.enabled` 返回 `VALIDATION_ERROR`
  - `TestValidate_AcceptsAllWhitelisted`：表驱动，13 个白名单 path 都通过
  - `TestDiff_ReturnsOnlyChangedPaths`：before/after 仅 `timeframe` 变更，diff 长度 1
  - `TestHandler_Returns400WithFieldDetails`：响应 `error.details.field=="informative_pairs"`
  - `TestValidate_RejectsWrongValueType`：`minimal_roi` 传字符串 `"abc"` 而非 object → 400 `VALIDATION_ERROR`，`details.reason=="invalid_type"`（确保值类型也做基本校验）
- 建议提交：`feat(hub): 运行参数白名单`

## 任务 17a：配置快照与 Launch Manifest 持久化

- 目标：落地 `config_snapshots` 与 `launch_manifests` 表；提供写入接口。
- 前置依赖：任务 05c、09、16
- 涉及文件：
  - `hub/migrations/004_runtime_config.sql`
  - `hub/internal/runtimeconfig/snapshots.go`
  - `hub/internal/runtimeconfig/snapshots_test.go`
- DDL：
  ```sql
  CREATE TABLE config_snapshots (
      id           UUID PRIMARY KEY,
      sha256       BYTEA NOT NULL UNIQUE,
      s3_key       TEXT NOT NULL,             -- configs/{sha256}.json
      created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
  );

  CREATE TABLE launch_manifests (
      id                      UUID PRIMARY KEY,
      strategy_revision_id    UUID,                          -- 可能为 NULL（配置变更无策略变动时）
      config_ref              TEXT NOT NULL,                 -- s3_key
      data_snapshot_id        UUID,
      pairlist_snapshot_id    UUID,
      config_files            JSONB NOT NULL DEFAULT '[]'::jsonb,
      cli_args                JSONB NOT NULL DEFAULT '[]'::jsonb,
      env_overrides_ref       TEXT,
      image_digest            TEXT,
      target_freqtrade_version TEXT NOT NULL,
      created_at              TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  CREATE INDEX idx_launch_manifests_config_ref ON launch_manifests(config_ref);
  ```
- 实现范围：
  ```go
  type Snapshot struct { ID uuid.UUID; SHA256 []byte; S3Key string }
  type Manifest struct {
      ID uuid.UUID
      StrategyRevisionID, DataSnapshotID, PairlistSnapshotID *uuid.UUID
      ConfigRef             string
      ConfigFiles, CLIArgs  []string
      EnvOverridesRef       string
      ImageDigest           string
      TargetFreqtradeVersion string
  }
  func (s *Service) SaveConfig(ctx context.Context, raw []byte) (*Snapshot, error)
  func (s *Service) CreateManifest(ctx context.Context, m Manifest) (*Manifest, error)
  ```
  - `SaveConfig` 计算 sha256；若 `sha256` 已存在，复用，不重复上传 S3
  - `CreateManifest` 创建后**不可变**，后续不允许 UPDATE
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/runtimeconfig -run TestSnapshotsAndManifest -v`
- 验收标准：
  - `TestSaveConfig_Dedupe`：相同 `raw` 两次调用 `SaveConfig`，`config_snapshots` 行数 == 1
  - `TestSaveConfig_PutsToS3`：S3 `Exists("configs/<hex>.json") == true`，读回内容精确等于 raw
  - `TestCreateManifest_FreezesAllInputs`：写入 `config_files`、`cli_args`、`env_overrides_ref`、`image_digest`，从库读回后字段全等
  - `TestCreateManifest_Immutable`：对同一 manifest 发起 UPDATE 不得改动字段（Repository 不暴露 Update 方法；`grep` 断言）
- 建议提交：`feat(hub): 配置快照与 launch manifest`

## 任务 17b：Drift 检测

- 目标：对比 `launch_manifest.config_ref`（desired）与 `show_config` 回读（effective），对白名单字段生成 drift 报告。
- 前置依赖：任务 17a、12
- 涉及文件：
  - `hub/internal/runtimeconfig/drift.go`
  - `hub/internal/runtimeconfig/drift_test.go`
  - `hub/migrations/004_runtime_config.sql`（追加 `bot_runtime_snapshots`）
- DDL（追加）：
  ```sql
  CREATE TABLE bot_runtime_snapshots (
      id                   UUID PRIMARY KEY,
      bot_id               UUID NOT NULL REFERENCES bots(id),
      launch_manifest_id   UUID NOT NULL REFERENCES launch_manifests(id),
      observed_config_ref  TEXT NOT NULL,
      drift_status         TEXT NOT NULL CHECK (drift_status IN ('no_drift','drift','error')),
      drift_fields         JSONB NOT NULL DEFAULT '[]'::jsonb,
      observed_at          TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  CREATE INDEX idx_bot_runtime_snapshots_bot ON bot_runtime_snapshots(bot_id, observed_at DESC);
  ```
- 实现范围：
  ```go
  type DriftField struct {
      Path   string
      Desired, Observed json.RawMessage
  }
  type DriftReport struct {
      Status string        // "no_drift" | "drift"
      Fields []DriftField  // 仅包含 AllowedPaths 子集
  }
  func ComputeDrift(desired, observed map[string]any) DriftReport
  func (s *Service) Observe(ctx context.Context, botID, launchManifestID uuid.UUID) (*DriftReport, error)
  // Observe 调用 FreqtradeClient.ShowConfig 得到 observed，再 SaveConfig，再 ComputeDrift
  ```
  - `ComputeDrift` 只对 §任务 16 的 `AllowedPaths` 做比较；非白名单差异**不**视作 drift
  - 两边的 value 通过规范化 JSON（数值与字符串 key 排序后 marshal）再 `bytes.Equal`
- 验证命令：
  - `cd hub && go test ./internal/runtimeconfig -run TestDrift -v`
- 验收标准：
  - `TestComputeDrift_NoChange_ReturnsNoDrift`：相同 map 返回 `status=="no_drift"`、`fields` 长度 0
  - `TestComputeDrift_OnlyWhitelisted`：白名单外字段差异不入 `fields`
  - `TestComputeDrift_DiffTimeframe_ReportsOnePath`：`timeframe 5m vs 15m` → `fields` 长度 1，`Path=="timeframe"`
  - `TestObserve_PersistsSnapshotWithStatus`：bot_runtime_snapshots 新增 1 行，`drift_status` 等于 compute 结果
  - `TestComputeDrift_DeeplyNested`：`exchange.pair_whitelist` 数组顺序变化但元素相同 → `no_drift`
- 建议提交：`feat(hub): 配置 drift 检测`

## 任务 18：Pairlist 快照

- 目标：将动态 pairlist 解析结果或用户静态 pairlist 固化为不可变快照。
- 前置依赖：任务 05c、12
- 涉及文件：
  - `hub/migrations/005_data_snapshots.sql`（仅 pairlist 表部分）
  - `hub/internal/data/pairlists.go`
  - `hub/internal/data/pairlists_handler.go`
  - `hub/internal/data/pairlists_test.go`
- DDL：
  ```sql
  CREATE TABLE pairlist_snapshots (
      id           UUID PRIMARY KEY,
      source_type  TEXT NOT NULL CHECK (source_type IN ('static','dynamic_resolved')),
      sha256       BYTEA NOT NULL UNIQUE,
      pairlist_ref TEXT NOT NULL,                 -- pairlists/{sha256}.json
      pair_count   INTEGER NOT NULL,
      created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  ```
- 实现范围：
  ```go
  type Snapshot struct { ID uuid.UUID; SourceType string; SHA256 []byte; Ref string; PairCount int }

  func (s *Service) FreezeStatic(ctx context.Context, pairs []string) (*Snapshot, error)
  func (s *Service) FreezeResolved(ctx context.Context, botID uuid.UUID) (*Snapshot, error)
  // FreezeResolved 调用 FreqtradeClient.ShowConfig 取 exchange.pair_whitelist；或调 Freqtrade 的 WS whitelist 消息最近缓存
  ```
  - 规范化：pairs 按字典序去重后 marshal，再 sha256
  - Handler：`POST /api/hub/v1/pairlists/resolve`（需幂等 key），请求 `{bot_id?:uuid, pairs?:[...]}`，响应 `{data:{id, source_type, pair_count}}`
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/data -run TestPairlist -v`
- 验收标准：
  - `TestFreezeStatic_Dedupe`：`["BTC/USDT","ETH/USDT"]` 与 `["ETH/USDT","BTC/USDT","BTC/USDT"]` 两次 freeze，表中只有 1 行，`pair_count==2`
  - `TestFreezeStatic_PutsToS3`：`pairlists/<hex>.json` 的内容是排序去重后的 JSON 数组
  - `TestFreezeResolved_UsesUpstreamWhitelist`：mock `ShowConfig` 返回 3 个 pair，`pair_count==3`，`source_type=="dynamic_resolved"`
- 建议提交：`feat(hub): pairlist 快照`

## 任务 19：数据快照与 startup buffer

- 目标：冻结回测输入数据面；提供 startup buffer 计算。
- 前置依赖：任务 18
- 涉及文件：
  - `hub/migrations/005_data_snapshots.sql`（追加 `data_snapshots` 表）
  - `hub/internal/data/snapshots.go`
  - `hub/internal/data/startup_buffer.go`
  - `hub/internal/data/snapshots_test.go`
  - `hub/internal/data/startup_buffer_test.go`
- DDL（追加）：
  ```sql
  CREATE TABLE data_snapshots (
      id                      UUID PRIMARY KEY,
      exchange                TEXT NOT NULL,
      trading_mode            TEXT NOT NULL CHECK (trading_mode IN ('spot','futures')),
      candle_types            JSONB NOT NULL,          -- ["spot","mark","funding_rate"]
      timeframes              JSONB NOT NULL,          -- ["5m","1h"]
      pairlist_snapshot_id    UUID NOT NULL REFERENCES pairlist_snapshots(id),
      timerange               TEXT NOT NULL,           -- "20240101-20240401"
      datadir_ref             TEXT NOT NULL,
      startup_buffer_candles  INTEGER NOT NULL,
      status                  TEXT NOT NULL DEFAULT 'pending'
                                CHECK (status IN ('pending','preparing','ready','failed')),
      created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
      updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  CREATE INDEX idx_data_snapshots_status ON data_snapshots(status);
  ```
- 实现范围：
  ```go
  // startup_buffer.go
  func ComputeStartupBuffer(strategyStartupCandles int, timeframes []string) int
  // 算法语义（明确版）：
  //   1. 将每个 timeframe 转为分钟数（如 "5m"→5, "1h"→60, "1d"→1440）
  //   2. 取 maxTFMinutes = max(所有 timeframe_minutes)
  //   3. buffer = ceil(strategyStartupCandles × maxTFMinutes / minTFMinutes × 1.2)
  //      其中 minTFMinutes = min(所有 timeframe_minutes)；若只有一个 TF 则 maxTFMinutes == minTFMinutes
  //   4. 若 timeframes 为空或只有一个 TF，简化为 ceil(strategyStartupCandles × 1.2)
  //   5. 返回 buffer（整数）
  ```
  - `data_snapshots.status` 必须从 `pending` 起步；转换合法路径 `pending→preparing→ready|failed`
  - 创建时若 `pairlist_snapshot_id` 为空 → `*APIError{Status:400, Code:"VALIDATION_ERROR", Details:{field:"pairlist_snapshot_id"}}`
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/data -run TestDataSnapshot -v`
- 验收标准：
  - `TestCreate_RequiresPairlistSnapshot`：`pairlist_snapshot_id==uuid.Nil` → 400 `VALIDATION_ERROR`
  - `TestCreate_DefaultStatusPending`
  - `TestStartupBuffer_5m_200`：`ComputeStartupBuffer(200, ["5m"])==240`（200 × 1.2，整除无需取整）
  - `TestStartupBuffer_5m_201_CeilRounding`：`ComputeStartupBuffer(201, ["5m"])==242`（201 × 1.2 = 241.2 → ceil = 242，验证向上取整）
  - `TestStartupBuffer_MultiTF_UsesRatio`：`ComputeStartupBuffer(200, ["5m","1h"])==2880`（200 × (60/5) × 1.2 = 2880，最大 TF=60m 最小 TF=5m，倍率=12）
  - `TestStartupBuffer_Empty_ReturnsSame`：`ComputeStartupBuffer(200, [])==240`（无 TF 时退化为 200 × 1.2）
  - `TestUpdateStatus_IllegalTransitionRejected`：从 `ready` 改回 `preparing` 返回 `ErrIllegalTransition`
- 建议提交：`feat(hub): 数据快照与 startup buffer`

## 任务 19b：Data/Pairlist/Manifest 只读 Handler

- 目标：为 data_snapshots、pairlist_snapshots、launch_manifests 补齐面向前端的只读 REST handler。
- 前置依赖：任务 18、19、17a、07
- 涉及文件：
  - `hub/internal/data/handler.go`
  - `hub/internal/data/handler_test.go`
  - `hub/internal/pairlists/handler.go`（追加 GET 端点）
  - `hub/internal/pairlists/handler_test.go`
  - `hub/internal/runtimeconfig/manifest_handler.go`
  - `hub/internal/runtimeconfig/manifest_handler_test.go`
- 端点与契约：

  | 方法 | 路径 | 最低角色 | 说明 |
  |---|---|---|---|
  | POST | `/api/hub/v1/data-snapshots` | operator | 创建 data snapshot |
  | GET | `/api/hub/v1/data-snapshots` | viewer | 列表，支持 `?status=ready` 过滤 |
  | GET | `/api/hub/v1/data-snapshots/{id}` | viewer | 单条详情 |
  | GET | `/api/hub/v1/pairlists/{id}` | viewer | 单条 pairlist snapshot |
  | GET | `/api/hub/v1/launch-manifests/{id}` | viewer | 单条 launch manifest |

- 实现范围：
  - 所有 handler 内部直接调用已有的 Repository/Service 层方法
  - POST `/data-snapshots` 创建后返回 201 + `{data: {id, status:"pending", ...}}`
  - GET 列表支持 `?status` 过滤，不分页（v0.5 暂不要求分页）
  - 404 时返回 `*APIError{Code:"NOT_FOUND"}`
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/data -run TestDataSnapshotHandler -v`
  - `cd hub && go test -tags=integration ./internal/pairlists -run TestPairlistHandler -v`
  - `cd hub && go test -tags=integration ./internal/runtimeconfig -run TestManifestHandler -v`
- 验收标准：
  - `TestDataSnapshotHandler_CreateReturns201`：POST 后响应码 201，`data.status=="pending"`
  - `TestDataSnapshotHandler_ListFilterByStatus`：有 2 条 `ready` + 1 条 `pending`，`?status=ready` 返回 2 条
  - `TestDataSnapshotHandler_GetNotFound_Returns404`：不存在的 UUID → 404 `NOT_FOUND`
  - `TestPairlistHandler_GetById`：已存在的 snapshot → 200，`data.pairs` 非空数组
  - `TestManifestHandler_GetById`：已存在的 manifest → 200，`data.config_snapshot_id` 非空
  - `TestManifestHandler_GetNotFound_Returns404`
- 建议提交：`feat(hub): data/pairlist/manifest 只读 handler`

## 任务 20：通用 Worker 任务模型与租约状态机

- 目标：`worker_tasks` 表 + Claim/Lease 状态机；不实现具体执行器。
- 前置依赖：任务 08、19
- 涉及文件：
  - `hub/migrations/006_worker_tasks.sql`
  - `hub/internal/backtests/task.go`
  - `hub/internal/backtests/repository.go`
  - `hub/internal/backtests/repository_test.go`
- DDL：
  ```sql
  CREATE TABLE worker_tasks (
      id                  UUID PRIMARY KEY,
      task_type           TEXT NOT NULL CHECK (task_type IN ('data_sync','backtest','validation')),
      payload             JSONB NOT NULL,
      status              TEXT NOT NULL DEFAULT 'queued'
                            CHECK (status IN ('queued','claimed','preparing','running','exporting','analyzing','uploading','completed','failed','canceled')),
      lease_id            UUID,
      lease_owner         TEXT,
      lease_expires_at    TIMESTAMPTZ,
      attempt             INTEGER NOT NULL DEFAULT 0,
      output_prefix       TEXT,
      last_error_code     TEXT,
      last_error_message  TEXT,
      created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
      updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  CREATE INDEX idx_worker_tasks_status_type ON worker_tasks(status, task_type);
  CREATE INDEX idx_worker_tasks_lease_expires ON worker_tasks(lease_expires_at) WHERE lease_id IS NOT NULL;
  ```
- 合法状态转换矩阵（实现必须对照）：
  - `queued → claimed`（Claim 成功）
  - `claimed → preparing → running → exporting → analyzing → uploading → completed`
  - 任意 ≠ `completed|failed|canceled` 状态 → `failed`（由 `Fail`）
  - 任意 ≠ `completed|failed|canceled` 状态 → `queued`（由 `RequeueExpiredLeases`）
  - `queued|claimed` → `canceled`（Cancel 指令）
- 实现范围：
  ```go
  type Task struct {
      ID uuid.UUID; Type string; Payload []byte; Status string
      LeaseID *uuid.UUID; LeaseOwner *string; LeaseExpiresAt *time.Time
      Attempt int
  }
  func (r *Repository) Enqueue(ctx, typ string, payload []byte) (*Task, error)
  func (r *Repository) Claim(ctx, typ, owner string, leaseTTL time.Duration) (*Task, error)
  // Claim：SELECT ... WHERE status='queued' AND task_type=$1 ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1
  //        UPDATE SET status='claimed', lease_id=uuid(), lease_owner=$2, lease_expires_at=now()+TTL
  func (r *Repository) Transition(ctx, id uuid.UUID, leaseID uuid.UUID, from, to string) error
  func (r *Repository) RequeueExpiredLeases(ctx) (int, error)
  ```
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/backtests -run TestTaskRepository -v`
- 验收标准：
  - `TestClaim_ExclusiveBetweenWorkers`：两个 goroutine 各 Claim，两个结果中 exactly one 拿到 non-nil Task
  - `TestClaim_RespectsTaskType`：`Enqueue("data_sync")` 两条后 `Claim("backtest")` 返回 nil 任务
  - `TestTransition_WrongLeaseRejected`：用错误 leaseID 调用 Transition → `ErrLeaseMismatch`
  - `TestRequeueExpired_MovesBackToQueued`：将 `lease_expires_at` 手动改为过去时，`RequeueExpiredLeases()` 返回 1，记录 `status=="queued"` 且 `lease_id IS NULL`
  - `TestTransition_IllegalPathRejected`：`queued → running` 直接跳转返回 `ErrIllegalTransition`
- 建议提交：`feat(hub): worker 任务模型与状态机`

## 任务 21a：Worker 协议 Claim/Heartbeat

- 目标：提供 claim 与 heartbeat 内部 API。
- 前置依赖：任务 20
- 涉及文件：
  - `hub/internal/backtests/worker_handler.go`（claim + heartbeat 部分）
  - `hub/internal/backtests/worker_handler_test.go`
  - `hub/internal/api/router.go`（挂载内部路由组）
- API 契约：
  ```
  POST /api/hub/internal/v1/worker-tasks/claim
  Headers: X-Worker-Token: <worker_token>
  Request: {"worker_id":"bt-1","task_type":"backtest"}
  Response: {"data":{"task_id":"...","lease_id":"...","task_type":"backtest","payload":{...}}}
           或 204 No Content（无任务可领）

  POST /api/hub/internal/v1/worker-tasks/{taskId}/heartbeat
  Headers: X-Worker-Token
  Request: {"lease_id":"...","phase":"running","progress_pct":60}
  Response: {"data":{"lease_expires_at":"..."}}
           或 409 TASK_LEASE_EXPIRED
  ```
- 实现范围：
  - Claim handler：内部调用 `Repository.Claim`
  - Heartbeat handler：校验 `lease_id`；续租 30s；允许设置 `phase` 且合法（按任务 20 的转换矩阵）
  - Worker token 校验由独立中间件 `RequireWorkerToken`（从 `HUB_WORKER_TOKEN` 环境变量读取；也可多 token 以 `,` 分隔）
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/backtests -run TestWorkerClaimHeartbeat -v`
- 验收标准：
  - `TestClaim_WithoutWorkerToken_Returns401`
  - `TestClaim_ReturnsTaskTypeInPayload`：返回体 `data.task_type == "backtest"`，`lease_id != Nil`
  - `TestClaim_NoTask_Returns204`
  - `TestHeartbeat_ValidLease_ExtendsTTL`：`lease_expires_at` > 旧值
  - `TestHeartbeat_WrongLease_Returns409TaskLeaseExpired`：`error.code == "TASK_LEASE_EXPIRED"`
  - `TestHeartbeat_PhaseTransition_Persists`：phase 从 `claimed→preparing` 合法；数据库 `status == "preparing"`
- 建议提交：`feat(hub): worker claim+heartbeat`

## 任务 21b：Worker 协议 Events + Complete + Fail

- 目标：剩余三个内部端点。
- 前置依赖：任务 21a
- 涉及文件：
  - `hub/internal/backtests/worker_handler.go`（events/complete/fail 部分）
  - `hub/internal/backtests/worker_events_repository.go`
  - `hub/migrations/006_worker_tasks.sql`（追加 `worker_events` 表）
- DDL（追加）：
  ```sql
  CREATE TABLE worker_events (
      task_id      UUID NOT NULL REFERENCES worker_tasks(id),
      event_seq    BIGINT NOT NULL,
      phase        TEXT NOT NULL,
      progress_pct INTEGER,
      message      TEXT,
      metrics      JSONB NOT NULL DEFAULT '{}'::jsonb,
      created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
      PRIMARY KEY (task_id, event_seq)
  );
  ```
- API 契约：
  ```
  POST /api/hub/internal/v1/worker-tasks/{taskId}/events
  Request: {"lease_id":"...","event_seq":7,"phase":"running","progress_pct":60,"message":"...","metrics":{...}}
  Response: 204 No Content

  POST /api/hub/internal/v1/worker-tasks/{taskId}/complete
  Request: {"lease_id":"...","artifact_prefix":"backtests/<task_id>/"}
  Response: 204

  POST /api/hub/internal/v1/worker-tasks/{taskId}/fail
  Request: {"lease_id":"...","error_code":"UPSTREAM_ERROR","error_message":"..."}
  Response: 204
  ```
- 实现范围：
  - Events 幂等：`INSERT ... ON CONFLICT (task_id,event_seq) DO NOTHING`
  - Complete：Transition 至 `completed`；Fail：Transition 至 `failed` 并写 `last_error_code/message`
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/backtests -run TestWorkerEvents -v`
- 验收标准：
  - `TestEvents_IdempotentBySeq`：相同 `task_id, event_seq` 两次 POST，`worker_events` 行数 == 1
  - `TestEvents_WrongLease_Returns409`
  - `TestComplete_SetsStatusCompleted`
  - `TestFail_PersistsErrorCode`：`worker_tasks.last_error_code == "UPSTREAM_ERROR"`
  - `TestComplete_OnAlreadyFailed_ReturnsConflict`：`from=failed to=completed` 非法 → 409
- 建议提交：`feat(hub): worker events+complete+fail`

## 任务 22：data-worker 数据同步执行器

- 目标：实现仅处理 `data_sync` 任务的独立进程；调用 `freqtrade download-data`。
- 前置依赖：任务 19、21b
- 涉及文件：
  - `hub/cmd/data-worker/main.go`
  - `hub/internal/data/worker.go`
  - `hub/internal/data/worker_test.go`
- 实现范围：
  ```go
  type DataSyncPayload struct {
      DataSnapshotID uuid.UUID
      Exchange        string
      TradingMode     string
      Timeframes      []string
      Pairs           []string
      Timerange       string    // "20240101-20240401"
      DataDir         string
  }
  type Worker struct { /* hubClient, exec fn */ }
  func (w *Worker) RunOnce(ctx context.Context) (bool, error)  // true = claimed 并处理了任务
  ```
  - RunOnce：Claim → Transition 至 `preparing` → 调用 `exec("freqtrade", "download-data", ...)` → 成功则把 `data_snapshots.status` 更新为 `ready` → Complete；失败 → Fail
  - CLI 命令行参数由 payload 字段拼出；禁止隐式读 env
  - `main.go`：启动 ticker 每 3s 调用 RunOnce；接收 SIGTERM 后优雅退出（releasing in-flight lease）
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/data -run TestDataWorker -v`
- 验收标准：
  - `TestRunOnce_MarksSnapshotReadyOnSuccess`：注入 fake `exec` 总是 exit 0；`data_snapshots.status == "ready"`
  - `TestRunOnce_DataSyncFails_SnapshotStaysPendingOrFailed`：fake exec exit 1 → `data_snapshots.status IN ('preparing','failed')`，`worker_tasks.status == "failed"`，`last_error_code == "DATA_SYNC_FAILED"`
  - `TestRunOnce_IgnoresBacktestTasks`：queue 中只有 `backtest` 任务时返回 `(false, nil)`
  - `TestGracefulShutdown_ReleasesLease`：发送 `SIGTERM` 信号后，进程在 **10s 内**退出；in-flight 任务的 `lease_id IS NULL` 且 `status` 回到 `queued`；退出码 0
- 建议提交：`feat(hub): data-worker`

## 任务 23：backtest-worker 执行器

- 目标：独立进程执行 `freqtrade backtesting`；阶段性上报。
- 前置依赖：任务 19、21b、17a
- 涉及文件：
  - `hub/cmd/backtest-worker/main.go`
  - `hub/internal/backtests/worker.go`
  - `hub/internal/backtests/worker_test.go`
- 实现范围：
  ```go
  type BacktestPayload struct {
      LaunchManifestID   uuid.UUID
      StrategyRef        string   // s3://... strategy bundle
      ConfigRef          string   // s3://... config snapshot
      DataSnapshotID     uuid.UUID
      ReproducibilityMode string  // "exploratory" | "publishable"
      ExtraCLIArgs       []string // e.g. ["--enable-protections"]
  }
  ```
  - 行为：
    1. Claim 后读 `data_snapshots`；若 `status != "ready"` → Fail with `DATA_SNAPSHOT_NOT_READY`
    2. 从 S3 拉取 strategy bundle、config snapshot 到本地临时目录
    3. Transition → `preparing`（发 Events `progress_pct=5`）
    4. Transition → `running`（`progress_pct=60`），启动 `freqtrade backtesting --cache none --export signals --backtest-directory <tmp> ...`
    5. exporting/analyzing/uploading 阶段 Events；每次 Events 使用递增 seq
    6. `--cache none` 对 `publishable` 模式强制存在；`exploratory` 可省略
    7. 完成 → Complete，`artifact_prefix="backtests/<task_id>/"`
  - 禁止通过 trade Bot REST 发起（grep 检查 `/api/v1/backtest`、`/api/v1/forceexit` 不出现）
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/backtests -run TestBacktestWorker -v`
- 验收标准：
  - `TestRunOnce_RejectsIfDataNotReady`：data_snapshot.status == "preparing" → fail，`last_error_code=="DATA_SNAPSHOT_NOT_READY"`
  - `TestRunOnce_PublishableRequiresCacheNone`：mode=publishable 且 payload `ExtraCLIArgs` 去掉 `--cache none` → `exec` 实际参数含 `--cache none`（由 stub 断言）
  - `TestRunOnce_EventsFireWithMonotonicSeq`：事件 seq 严格递增 1,2,3,4,5
  - `TestRunOnce_DoesNotCallTradeBotBacktest`：`grep -rE "/api/v1/(backtest|forceexit|forceenter)" hub/internal/backtests/worker.go` 返回 0 行
- 建议提交：`feat(hub): backtest-worker`

## 任务 24：回测产物上传与索引

- 目标：将 worker 产出的回测产物上传至 S3 并在 Postgres 建索引。
- 前置依赖：任务 23、05c
- 涉及文件：
  - `hub/migrations/007_backtest_results.sql`
  - `hub/internal/backtests/artifacts.go`
  - `hub/internal/backtests/artifacts_test.go`
- DDL：
  ```sql
  CREATE TABLE backtest_results (
      id              UUID PRIMARY KEY,
      task_id         UUID NOT NULL UNIQUE REFERENCES worker_tasks(id),
      report_zip_ref  TEXT NOT NULL,          -- backtests/{task_id}/report.zip
      report_meta_ref TEXT NOT NULL,
      signals_ref     TEXT,
      analysis_prefix TEXT NOT NULL,          -- backtests/{task_id}/analysis/
      metrics         JSONB NOT NULL DEFAULT '{}'::jsonb,  -- 从 report.meta.json 提取的关键指标
      created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  ```
- 实现范围：
  ```go
  type UploadInput struct {
      TaskID      uuid.UUID
      LocalDir    string   // worker 本地输出目录
  }
  func (s *Service) Upload(ctx context.Context, in UploadInput) (*BacktestResult, error)
  // 要求 LocalDir 下存在 report.zip 与 report.meta.json；缺失返回 *APIError{Code:"ARTIFACTS_MISSING"}
  // 从 report.meta.json 读 {total_profit, sharpe, max_drawdown, trade_count} 写入 metrics
  ```
  - 上传 content-type：`report.zip` → `application/zip`；`*.json` → `application/json`
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/backtests -run TestUploadArtifacts -v`
- 验收标准：
  - `TestUpload_RejectsWhenReportMissing`：缺 `report.zip` → `ARTIFACTS_MISSING`
  - `TestUpload_PutsAllFiles`：S3 中四条 key 存在：`backtests/<tid>/report.zip`、`report.meta.json`、`signals.pkl`（有则存）、`analysis/index.html`
  - `TestUpload_IndexesRow`：Postgres `backtest_results` 新增 1 行；`metrics.total_profit` 与 `report.meta.json` 的值相等
  - `TestUpload_IdempotentByTaskID`：两次 Upload 同一 task_id，表中行数仍为 1（UNIQUE 约束）
- 建议提交：`feat(hub): 回测产物上传与索引`

## 任务 24b：Backtest 公共 API Handler

- 目标：补齐面向前端的回测任务创建、列表、详情 REST handler。
- 前置依赖：任务 20、21b、24〇07
- 涉及文件：
  - `hub/internal/backtests/handler.go`
  - `hub/internal/backtests/handler_test.go`
- 端点与契约：

  | 方法 | 路径 | 最低角色 | 说明 |
  |---|---|---|---|
  | POST | `/api/hub/v1/backtests` | operator | 创建回测任务，入队 worker_tasks |
  | GET | `/api/hub/v1/backtests` | viewer | 列表，支持 `?status=completed` 过滤 |
  | GET | `/api/hub/v1/backtests/{taskId}` | viewer | 单条详情，含 worker_tasks + backtest_results(if any) |

- 实现范围：
  - POST 创建流程：
    1. 校验 `launch_manifest_id`、`data_snapshot_id`、`strategy_ref` 非空
    2. 检查 `data_snapshots.status == "ready"`，否则 409 `DATA_SNAPSHOT_NOT_READY`
    3. 写入 `worker_tasks`，`task_type="backtest"`、`status="queued"`
    4. 返回 201 + `{data: {task_id, status:"queued"}}`
  - GET 列表：支持 `?status` 过滤；返回 `task_id`、`task_type`、`status`、`created_at`
  - GET 详情：若 `backtest_results` 存在则嵌套返回 `metrics`；否则 `result: null`
  - 需要 `Idempotency-Key` for POST
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/backtests -run TestBacktestHandler -v`
- 验收标准：
  - `TestBacktestHandler_CreateReturns201`：POST 后响应码 201，`data.status=="queued"`
  - `TestBacktestHandler_CreateRejectsWhenDataNotReady`：`data_snapshot.status=="preparing"` → 409 `DATA_SNAPSHOT_NOT_READY`
  - `TestBacktestHandler_ListFilterByStatus`：有 2 条 `completed` + 1 条 `queued`，`?status=completed` 返回 2 条
  - `TestBacktestHandler_GetDetailIncludesMetrics`：已有 `backtest_results` 的任务，`data.result.metrics.total_profit` 非空
  - `TestBacktestHandler_GetNotFound_Returns404`：不存在的 taskId → 404 `NOT_FOUND`
  - `TestBacktestHandler_CreateIdempotent`：同 `Idempotency-Key` 两次 POST，`worker_tasks` 行数仍为 1
- 建议提交：`feat(hub): backtest 公共 API handler`

## 任务 25a-i：质量闸门 DDL + 模型 + 入队 Handler

- 目标：创建 `quality_gates` 表、Go 模型、以及发起质量闸门验证的 handler（入队操作）。
- 前置依赖：任务 20、21b、24
- 涉及文件：
  - `hub/migrations/007_backtest_results.sql`（追加 `quality_gates`）
  - `hub/internal/backtests/quality_gate.go`（模型 + Repository）
  - `hub/internal/backtests/validations_handler.go`
  - `hub/internal/backtests/quality_gate_test.go`
- DDL（追加）：
  ```sql
  CREATE TABLE quality_gates (
      id                UUID PRIMARY KEY,
      backtest_task_id  UUID NOT NULL REFERENCES worker_tasks(id),
      gate_type         TEXT NOT NULL CHECK (gate_type IN ('lookahead','recursive')),
      status            TEXT NOT NULL CHECK (status IN ('pending','passed','failed','unverified')),
      coverage_pct      NUMERIC(5,2),
      summary_ref       TEXT,
      override_by       UUID,
      override_reason   TEXT,
      created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  CREATE UNIQUE INDEX idx_quality_gates_task_type ON quality_gates(backtest_task_id, gate_type);
  ```
- 实现范围：
  - Go 模型 `QualityGate` struct 与 Repository CRUD
  - 发起闸门 = enqueue 一个 `task_type=validation` worker_task，payload 含 `backtest_task_id`、`gate_type`
  - 同时在 `quality_gates` 表插入 `status="pending"` 行
  - Handler：
    - `POST /api/hub/v1/backtests/{taskId}/validations/lookahead`（幂等，需 `Idempotency-Key`）
    - `POST /api/hub/v1/backtests/{taskId}/validations/recursive`（幂等，需 `Idempotency-Key`）
  - 若 `backtest_task.status != "completed"` → 409 `TASK_NOT_COMPLETED`
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/backtests -run TestQualityGateEnqueue -v`
- 验收标准：
  - `TestEnqueueLookahead_CreatesWorkerTask`：POST 后 `worker_tasks` 新增 1 行 `task_type=="validation"`
  - `TestEnqueueLookahead_CreatesGateRow`：`quality_gates` 新增 1 行 `gate_type=="lookahead"`, `status=="pending"`
  - `TestEnqueueRecursive_BacktestNotCompleted_Returns409`：`worker_tasks.status=="queued"` → 409 `TASK_NOT_COMPLETED`
  - `TestValidationsHandler_RequiresIdempotencyKey`：缺少 header → 400 `IDEMPOTENCY_KEY_REQUIRED`
  - `TestEnqueue_DuplicateGateType_Returns200`：同一 `backtest_task_id` + `gate_type` 重复 POST 返回 200（幂等），不新增行
- 建议提交：`feat(hub): 质量闸门 DDL 与入队 handler`

## 任务 25a-ii：质量闸门执行逻辑（lookahead + recursive 解析）

- 目标：实现 validation-worker 执行 `freqtrade lookahead-analysis` / `recursive-analysis` 并解析结果更新 `quality_gates`。
- 前置依赖：任务 25a-i、21b
- 涉及文件：
  - `hub/internal/backtests/validation_worker.go`
  - `hub/internal/backtests/validation_worker_test.go`
- 实现范围：
  - 沿用 backtest-worker 通用框架（Claim → Execute → Complete/Fail）
  - 执行 `freqtrade lookahead-analysis` 或 `recursive-analysis`（根据 payload.gate_type）
  - 成功解析产物后更新 `quality_gates`：
    - `lookahead`：`has_bias==true` → `failed`；信号覆盖率 < 50% → `unverified`；否则 `passed`
    - `recursive`：偏差指标最大值 < `0.02`（环境变量 `HUB_RECURSIVE_THRESHOLD` 可覆盖）→ `passed`；否则 `failed`
  - 执行失败时 `quality_gates.status` 保持 `pending`，`worker_tasks.status` 设为 `failed`
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/backtests -run TestQualityGateExec -v`
- 验收标准：
  - `TestLookahead_HasBias_MarksFailed`：fake exec 输出含 `has_bias: true` → `quality_gates.status=="failed"`
  - `TestLookahead_CoverageBelow50_MarksUnverified`：覆盖率 = 30% → `status=="unverified"`
  - `TestLookahead_Normal_MarksPassed`：无 bias 且覆盖率 > 50% → `status=="passed"`
  - `TestRecursive_OverThreshold_MarksFailed`：偏差 0.05 > 0.02 → `status=="failed"`
  - `TestRecursive_BelowThreshold_MarksPassed`：偏差 0.01 < 0.02 → `status=="passed"`
- 建议提交：`feat(hub): 质量闸门执行逻辑`

## 任务 25b：Publishability 汇总决策

- 目标：根据质量闸门、数据快照、pairlist、drift 等综合判定回测是否 `publishable`。
- 前置依赖：任务 17b、18、19、24、25a-ii
- 涉及文件：
  - `hub/internal/backtests/publishability.go`
  - `hub/internal/backtests/publishability_test.go`
  - `hub/internal/backtests/validations_handler.go`（追加 GET 只读端点）
- 决策规则（严格按以下顺序）：
  1. 回测 `worker_tasks.status != completed` → `not_publishable`（reason=`task_not_completed`）
  2. `data_snapshot.status != ready` → `not_publishable`（reason=`data_not_ready`）
  3. `pairlist_snapshot.source_type != "static"` 且未配置 manual override → `not_publishable`（reason=`dynamic_pairlist_not_frozen`）
  4. `reproducibility_mode != "publishable"` → `not_publishable`（reason=`not_publishable_mode`）
  5. 任一 `quality_gate.status == "failed"` 且无 override → `not_publishable`（reason=`quality_gate_failed`）
  6. 任一 `quality_gate.status == "unverified"` 且无 override → `not_publishable`（reason=`quality_gate_unverified`）
  7. 否则 → `publishable`
- 实现范围：
  ```go
  type Publishability struct {
      Status string       // "publishable" | "not_publishable"
      Reason string       // 空或上述 reason 常量
      Detail map[string]any
  }
  func (s *Service) EvaluatePublishability(ctx context.Context, taskID uuid.UUID) (*Publishability, error)
  func (s *Service) GrantManualOverride(ctx context.Context, gateID uuid.UUID, approver uuid.UUID, reason string) error
  // override：写 quality_gates.override_by / override_reason；同时审计
  ```
  - Handler `GET /api/hub/v1/backtests/{taskId}/validations` 返回：
    ```json
    {"data":{"publishability":{"status":"not_publishable","reason":"quality_gate_failed"},
             "gates":[{"gate_type":"lookahead","status":"failed","coverage_pct":72.0}]}}
    ```
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/backtests -run TestPublishability -v`
- 验收标准：
  - `TestPublishability_AllGreen_Publishable`
  - `TestPublishability_DataNotReady_BlocksEvenIfGatePassed`
  - `TestPublishability_DynamicPairlist_Blocks`：除非 `manual_override` 明确，`pairlist_snapshot.source_type=="dynamic_resolved"` 阻断
  - `TestPublishability_FailedGate_Blocks`
  - `TestGrantOverride_WritesAuditAndApprover`：审计链新增 1 条；`quality_gates.override_by` 非空；`EvaluatePublishability` 结果变 `publishable`
  - `TestGrantOverride_RequiresReason`：空 reason → `VALIDATION_ERROR`
- 建议提交：`feat(hub): publishability 判定`

## 任务 26：Deployment 模型与 Launch Manifest 引用

- 目标：落地 `deployments` 表（`launch_manifests` 已在 17a 完成）。
- 前置依赖：任务 17a、25b
- 涉及文件：
  - `hub/migrations/008_launch_manifests_and_deployments.sql`
  - `hub/internal/deployments/repository.go`
  - `hub/internal/deployments/repository_test.go`
- DDL：
  ```sql
  CREATE TABLE deployments (
      id                   UUID PRIMARY KEY,
      source_task_id       UUID REFERENCES worker_tasks(id),
      target_bot_id        UUID NOT NULL REFERENCES bots(id),
      launch_manifest_id   UUID NOT NULL REFERENCES launch_manifests(id),
      mode                 TEXT NOT NULL CHECK (mode IN ('dry_run','live')),
      drift_status         TEXT CHECK (drift_status IN ('no_drift','drift','error')),
      observed_at          TIMESTAMPTZ,
      created_by           UUID NOT NULL REFERENCES hub_users(id),
      created_at           TIMESTAMPTZ NOT NULL DEFAULT now()
  );
  CREATE INDEX idx_deployments_bot_mode ON deployments(target_bot_id, mode, created_at DESC);
  CREATE INDEX idx_deployments_source_task ON deployments(source_task_id);
  ```
- 实现范围：
  ```go
  type Deployment struct {
      ID, SourceTaskID              uuid.UUID
      TargetBotID, LaunchManifestID uuid.UUID
      Mode, DriftStatus             string
      CreatedBy                     uuid.UUID
  }
  func (r *Repository) Create(ctx context.Context, d Deployment) error
  func (r *Repository) ListByBot(ctx context.Context, botID uuid.UUID, mode string, limit int) ([]Deployment, error)
  func (r *Repository) UpdateDrift(ctx context.Context, id uuid.UUID, status string) error
  func (r *Repository) ExistsDryRun(ctx context.Context, sourceTaskID uuid.UUID) (bool, error)
  ```
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/deployments -run TestDeploymentRepository -v`
- 验收标准：
  - `TestCreate_RequiresLaunchManifest`：不存在的 `launch_manifest_id` → FK 错
  - `TestCreate_EnforcesModeCheck`：`mode="sandbox"` → CHECK 错
  - `TestListByBot_OrdersDescByCreatedAt`
  - `TestUpdateDrift_OnlyValidStatus`：`drift_status="weird"` → CHECK 错
  - `TestExistsDryRun_TrueAfterCreate`
- 建议提交：`feat(hub): deployments 表`

## 任务 27：dry-run 发布编排

- 目标：从 `publishable` 回测一键发布到 dry_run Bot。
- 前置依赖：任务 12、17a、17b、25b、26
- 涉及文件：
  - `hub/internal/deployments/service.go`
  - `hub/internal/deployments/handler.go`
  - `hub/internal/deployments/service_test.go`
- API 契约：
  ```
  POST /api/hub/v1/backtests/{taskId}/publish/dry-run
  Headers: Authorization, Idempotency-Key
  Role: operator
  Request: {"target_bot_id":"uuid"}
  Response: {"data":{"deployment_id":"...","drift_status":"no_drift|drift","launch_manifest_id":"..."}}
  ```
- 实现步骤（严格按此顺序）：
  1. RBAC operator
  2. `EvaluatePublishability(taskID).Status == "publishable"`，否则 `409 BACKTEST_NOT_PUBLISHABLE`
  3. 目标 bot `mode == "trade_dry"`，否则 `409 BOT_MODE_MISMATCH`
  4. 拿到/复用回测任务对应的 `launch_manifest_id`
  5. 调用 FreqtradeClient 触发 reload-config 流程（写 `running_launch_ref` 到 `bots`）
  6. `drift.Observe()` 得到 `drift_status`
  7. 写 `deployments` + 审计链
  8. 返回 deployment
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/deployments -run TestPublishDryRun -v`
- 验收标准：
  - `TestPublishDryRun_NotPublishable_Returns409`：`error.code=="BACKTEST_NOT_PUBLISHABLE"`
  - `TestPublishDryRun_WrongBotMode_Returns409`：target `mode=="trade_live"` → `BOT_MODE_MISMATCH`
  - `TestPublishDryRun_CreatesDeploymentAndAudit`：`deployments` +1 行；`audit_logs` +1 行且 `action=="deployment.publish_dry_run"`
  - `TestPublishDryRun_PersistsDriftStatus`：fake ShowConfig 返回 drift → `deployments.drift_status=="drift"`
  - `TestPublishDryRun_IdempotentBySameKey`：同 Idempotency-Key 两次，第 2 次返回第 1 次 deployment_id，表中仅 1 行
- 建议提交：`feat(hub): dry-run 发布编排`

## 任务 28：live 发布编排

- 目标：live 发布需要 admin + 确认短语 + 已有 dry-run 历史 + 目标 bot 为 `trade_live`。
- 前置依赖：任务 27
- 涉及文件：
  - `hub/internal/deployments/live.go`
  - `hub/internal/deployments/live_test.go`
  - `hub/internal/deployments/handler.go`
- API 契约：
  ```
  POST /api/hub/v1/backtests/{taskId}/publish/live
  Headers: Authorization, Idempotency-Key
  Role: admin
  Request: {"target_bot_id":"uuid","confirm_phrase":"PUBLISH LIVE"}
  Response: {"data":{"deployment_id":"...","launch_manifest_id":"..."}}
  ```
- 前置校验：
  1. RBAC admin
  2. `confirm_phrase == "PUBLISH LIVE"`，否则 `400 VALIDATION_ERROR`
  3. `EvaluatePublishability == publishable`
  4. 目标 bot `mode == "trade_live"`
  5. `deployments.ExistsDryRun(source_task_id) == true` 且至少一条 dry-run 的 `drift_status != 'error'`
  6. 审计 + 幂等
- 验证命令：
  - `cd hub && go test -tags=integration ./internal/deployments -run TestPublishLive -v`
- 验收标准：
  - `TestPublishLive_NotAdmin_Returns403`
  - `TestPublishLive_NoConfirmPhrase_Returns400`
  - `TestPublishLive_NoPriorDryRun_Returns409`：`error.code=="LIVE_REQUIRES_DRY_RUN_HISTORY"`
  - `TestPublishLive_WrongBotMode_Returns409`：target `mode=="trade_dry"` → `BOT_MODE_MISMATCH`
  - `TestPublishLive_CreatesSeparateDeployment`：与 dry_run deployment **不同 id**，`mode=="live"`
  - `TestPublishLive_AuditsAdminActor`：`audit_logs.actor_id == admin_user_id`，`action == "deployment.publish_live"`
- 建议提交：`feat(hub): live 发布编排`

## 任务 29：FreqAI 能力检测后端

- 目标：只做 capability detection；未启用返回 `FEATURE_NOT_ENABLED`。
- 前置依赖：任务 12、13
- 涉及文件：
  - `hub/internal/freqai/service.go`
  - `hub/internal/freqai/handler.go`
  - `hub/internal/freqai/service_test.go`
- API 契约：
  ```
  GET /api/hub/v1/bots/{id}/freqai/summary
  Role: viewer
  Response 200 (enabled):
    {"data":{"enabled":true,"live_retrain_hours":24,"identifier":"...","target_columns":["&s-up"]}}
  Response 409 (disabled):
    {"error":{"code":"FEATURE_NOT_ENABLED","message":"FreqAI is not enabled for this bot."}}
  ```
- 实现范围：
  ```go
  type Capability struct {
      Enabled          bool
      LiveRetrainHours int
      Identifier       string
      TargetColumns    []string
  }
  func (s *Service) Detect(ctx context.Context, botID uuid.UUID) (*Capability, error)
  // 读 ShowConfig 顶层 freqai 对象；enabled=false 则 Capability{Enabled:false}
  ```
  - Summary handler：`Detect.Enabled==false` → `*APIError{Status:409, Code:"FEATURE_NOT_ENABLED"}`
  - 仅暴露 `target_columns`；即使上游 `ShowConfig` 同时返回 `feature_columns`（如 `%-rsi`）也不得进入响应
  - 不访问 `backtest_results.metrics`
- 验证命令：
  - `cd hub && go test ./internal/freqai -v`
- 验收标准：
  - `TestDetect_EnabledTrue_ReturnsCapability`：fake `ShowConfig` 含 `freqai.enabled=true, live_retrain_hours=24, identifier="btc-1", target_columns:["&s-up"], feature_columns:["%-rsi"]` → `Capability.Enabled==true`、`LiveRetrainHours==24`、`Identifier=="btc-1"`、`TargetColumns==[]string{"&s-up"}`
  - `TestDetect_EnabledFalse_ReturnsDisabledCapability`：`Capability.Enabled==false`
  - `TestHandlerSummary_Disabled_Returns409`：`GET /api/hub/v1/bots/{id}/freqai/summary` 返回 409，响应体精确包含 `error.code=="FEATURE_NOT_ENABLED"` 与 `error.request_id` 非空
  - `TestHandlerSummary_Enabled_OmitsFeatureColumns`：响应 JSON `data.target_columns==["&s-up"]`，且响应体字符串不包含 `"%-rsi"`
- 建议提交：`feat(hub): freqai 条件能力检测`

## 任务 30a：前端应用壳 + API 客户端

- 目标：在已初始化的前端骨架上补齐应用壳、路由守卫与统一 `fetch` API 客户端。
- 前置依赖：任务 02、06、07
- 涉及文件：
  - `hub/web/src/main.tsx`
  - `hub/web/src/app/AppShell.tsx`
  - `hub/web/src/app/router.tsx`
  - `hub/web/src/app/query-client.ts`
  - `hub/web/src/app/router.test.tsx`
  - `hub/web/src/lib/api/client.ts`
  - `hub/web/src/lib/api/types.ts`
  - `hub/web/src/lib/api/client.test.ts`
- 实现范围：
  ```ts
  // lib/api/client.ts
  export class ApiError extends Error {
    constructor(
      public status: number,
      public code: string,
      public requestId?: string,
      public details?: unknown,
    ) {
      super(code);
    }
  }

  type AuthHooks = {
    getAccessToken?: () => string | undefined;
    refreshTokens?: () => Promise<boolean>;
    onUnauthorized?: () => void;
  };

  export function configureApiClient(nextHooks: AuthHooks): void;
  export async function apiRequest<T>(path: string, init?: RequestInit): Promise<T>;
  ```
  - `apiRequest` 固定 `baseURL="/api/hub/v1"`，使用原生 `fetch`；自动解析成功 envelope `{"data":...}` 与失败 envelope `{"error":...}`
  - `apiRequest` 自动注入 `Authorization: Bearer <token>`；首个 401 时调用 `refreshTokens()` 并仅重试一次；再次 401 时调用 `onUnauthorized()`
  - Router 采用 `<RouterProvider>` + `createBrowserRouter`；定义 `ProtectedRoute`（未登录 → `/login` 重定向）
  - `AppShell.tsx` 负责挂载 `QueryClientProvider`、全局路由 outlet 与基础 layout
  - `QueryClient`：`staleTime: 15_000`, `gcTime: 300_000`
  - 所有错误码通过 `ApiError.code` 暴露；UI 不应直接字符串匹配 message
- 验证命令：
  - `cd hub/web && pnpm vitest run src/lib/api/client.test.ts src/app/router.test.tsx`
- 验收标准：
  - `client.ts_ParsesBackendError`：mock `fetch` 返回 `422` 与 `{error:{code:"VALIDATION_ERROR",request_id:"abc",details:{field:"timeframe"}}}` → 抛出 `ApiError`，且 `status==422`、`code=="VALIDATION_ERROR"`、`requestId=="abc"`、`details.field=="timeframe"`
  - `client.ts_NetworkFailureRaisesNetworkError`：`fetch` reject 时抛出 `ApiError`，且 `status==0`、`code=="NETWORK_ERROR"`
  - `client.ts_RetriesOnceAfterRefresh`：首次请求 401、`refreshTokens()` 返回 `true`、第二次请求 200 → `fetch` 总调用次数精确等于 2，第二次请求头包含刷新后的 Bearer token
  - `router.tsx_ProtectedRouteRedirects`：在 `createMemoryRouter` 中未登录访问 `/` → `screen.getByTestId("login-page")` 存在，且当前页面不渲染受保护 outlet
- 建议提交：`feat(web): 增加应用壳与 fetch 客户端`

## 任务 30b：登录页与 Auth Store

- 目标：登录表单 + Zustand authStore + token 存储策略。
- 前置依赖：任务 30a、06
- 涉及文件：
  - `hub/web/src/features/auth/LoginPage.tsx`
  - `hub/web/src/features/auth/authStore.ts`
  - `hub/web/src/features/auth/LoginPage.test.tsx`
  - `hub/web/src/app/router.tsx`（引用）
- 实现范围：
  ```ts
  // authStore.ts
  type AuthState = {
    accessToken?: string;
    refreshToken?: string;
    user?: { id: string; username: string; role: "admin"|"operator"|"viewer" };
    login(username: string, password: string): Promise<void>;
    refreshSession(): Promise<boolean>;
    logout(): void;
  };
  export const useAuth = create<AuthState>()(persist(...));
  ```
  - token 持久化采用 `sessionStorage`（而非 localStorage），`persist` key 固定为 `"hub-auth"`，进程关闭即丢失
  - `login()` 调用 `POST /auth/login`，将响应中的 `access_token` / `refresh_token` 映射为 store 内的 `accessToken` / `refreshToken`
  - `refreshSession()` 调用 `POST /auth/refresh`，成功后仅更新 token 字段并返回 `true`
  - 启动时通过 `configureApiClient({ getAccessToken, refreshTokens: refreshSession, onUnauthorized: logout })` 接入 30a 的 fetch 客户端
  - 登录表单：username + password + submit；loading、错误提示
  - **严禁** 在前端持久化 Bot 上游凭据（仅走后端）
- 验证命令：
  - `cd hub/web && pnpm vitest run src/features/auth/LoginPage.test.tsx`
- 验收标准：
  - `LoginPage_SubmitsAndPersistsToken`：fake API 返回 `{data:{access_token:"a1",refresh_token:"r1",user:{username:"alice"}}}` → `sessionStorage.getItem("hub-auth")` 非空，且反序列化后 `state.accessToken=="a1"`、`state.user.username=="alice"`
  - `LoginPage_WrongPassword_ShowsErrorFromApiErrorCode`：`error.code=="INVALID_CREDENTIALS"` 时渲染 `data-testid="login-error"`，文本精确等于 `"用户名或密码错误"`
  - `AuthStore_DoesNotPersistBotTokens`：`Object.keys(sessionStorage)` 精确等于 `["hub-auth"]`，且存储 JSON 字符串不包含 `bot_`、`ws_token`、`freqtrade_`
  - `LogoutClearsStorage`：调用 `logout()` 后 `sessionStorage.getItem("hub-auth")==null`，且 `useAuth.getState().accessToken===undefined`
- 建议提交：`feat(web): 增加登录页与认证状态`

## 任务 31a：Dashboard 页面

- 目标：实现聚合仪表盘页面，仅负责总览卡片与 bot 列表。
- 前置依赖：任务 13、30a、30b
- 涉及文件：
  - `hub/web/src/features/dashboard/DashboardPage.tsx`
  - `hub/web/src/features/dashboard/DashboardPage.test.tsx`
- 实现范围：
  - 页面路径 `/`
  - 顶部卡片：总开放交易、总收益 %；分别请求 `/aggregate/open-trades`、`/aggregate/profit`
  - Bot 列表表格：列 = `id`、`name`、`mode`、`state`（徽章）、`version`
  - 页面上所有关键元素加 `data-testid`
    - `aggregate-open-trades`
    - `aggregate-profit-pct`
    - `bot-row-${bot.id}`
  - 使用 TanStack Query，`refetchInterval: 30_000`
- 验证命令：
  - `cd hub/web && pnpm vitest run src/features/dashboard/DashboardPage.test.tsx`
- 验收标准：
  - `DashboardPage_RendersAggregateCards`：MSW mock `/aggregate/open-trades` 返回 `{data:{total:8}}`、`/aggregate/profit` 返回 `{data:{profit_pct:12.5}}` → `getByTestId("aggregate-open-trades")` 文本精确等于 `"8"`，`getByTestId("aggregate-profit-pct")` 文本精确等于 `"12.5%"`
  - `DashboardPage_RendersBotRows`：mock `/bots` 返回 2 条 bot → DOM 中存在 `data-testid="bot-row-bot-1"` 与 `data-testid="bot-row-bot-2"`
  - `DashboardPage_RefetchOnIntervalMocked`：`vi.useFakeTimers()` 推进 30s 后，`/aggregate/open-trades` 与 `/aggregate/profit` 请求次数各增加 1 次
- 建议提交：`feat(web): 增加 dashboard 页面`

## 任务 31b：WebSocket 客户端

- 目标：实现可重连、可续传的前端 WS 客户端，不包含页面渲染。
- 前置依赖：任务 15b、30a、30b
- 涉及文件：
  - `hub/web/src/lib/ws/client.ts`
  - `hub/web/src/lib/ws/client.test.ts`
- 实现范围：
  ```ts
  export type Envelope = {
    type: string;
    bot_id: string;
    event_id: string;
    event_seq: number;
    ts: string;
    data: unknown;
  };

  export class WSClient {
    subscribe(botIds: string[], onMsg: (ev: Envelope) => void): () => void;
  }
  ```
  - 连接地址固定 `/api/hub/v1/ws?bot_ids=...`
  - 内部保存 `lastSeqByBot`；收到消息后仅接受 `event_seq` 严格大于当前已记录序号的事件
  - 自动重连退避：1s / 2s / 4s / 8s ... 上限 30s
  - 重连后首帧发送订阅消息：
    ```json
    {"type":"subscribe","bot_ids":["bot-a"],"last_seq":{"bot-a":1}}
    ```
  - 最后一个订阅者释放后，主动关闭 socket
- 验证命令：
  - `cd hub/web && pnpm vitest run src/lib/ws/client.test.ts`
- 验收标准：
  - `WSClient_ReconnectsWithLastSeq`：第一次连接收到 `{bot_id:"bot-a",event_seq:1}` 后断开，再次连接发送的 subscribe 消息精确包含 `last_seq.bot-a==1`
  - `WSClient_DeduplicatesReplayEvents`：同一个 `bot_id` 连续收到两条 `event_seq==7` 事件 → 回调仅触发 1 次
  - `WSClient_ClosesSocketWhenNoSubscribers`：调用最后一个 `unsubscribe()` 后，fake socket 的 `close()` 调用次数精确等于 1
- 建议提交：`feat(web): 增加 websocket 客户端`

## 任务 31c：Bot 详情页面

- 目标：实现单 bot 详情页，并接入 31b 的 WS 客户端刷新详情。
- 前置依赖：任务 13、31b
- 涉及文件：
  - `hub/web/src/features/bots/BotDetailPage.tsx`
  - `hub/web/src/features/bots/BotDetailPage.test.tsx`
- 实现范围：
  - 页面路径 `/bots/:id`
  - 初始加载接口：
    - `/bots/{id}/status`
    - `/bots/{id}/count`
    - `/bots/{id}/profit`
    - `/bots/{id}/locks`
  - 页面关键节点必须包含：
    - `data-testid="bot-status"`
    - `data-testid="bot-open-trades"`
    - `data-testid="bot-profit-pct"`
    - `data-testid="bot-lock-row-${lock.id}"`
  - 进入页面后调用 `wsClient.subscribe([id], ...)`
  - 收到 `entry` / `exit` / `bot_state` 事件后，至少失效 `["bot", id, "status"]` 与 `["bot", id, "profit"]` 两个 query key
  - 若 `/bots/{id}/status` 返回 `error.code=="BOT_AUTH_EXPIRED"`，展示 `role="alert"` 的重新授权横幅
- 验证命令：
  - `cd hub/web && pnpm vitest run src/features/bots/BotDetailPage.test.tsx`
- 验收标准：
  - `BotDetailPage_RendersStatusAndLocks`：mock 返回 `status:"running"` 与 2 条锁记录 → `getByTestId("bot-status")` 文本精确等于 `"running"`，且存在 `bot-lock-row-lock-1`
  - `BotDetailPage_WSUpdateTriggersRefetch`：fake `WSClient` 发出 `{type:"entry",bot_id:"bot-1",event_seq:1}` → `/bots/bot-1/status` 与 `/bots/bot-1/profit` 请求次数各增加 1 次
  - `BotDetailPage_ShowsAuthExpiredBanner`：`GET /bots/bot-1/status` 返回 `BOT_AUTH_EXPIRED` → 页面出现 `role="alert"`，且文本精确包含 `"需要重新授权"`
- 建议提交：`feat(web): 增加 bot 详情页面`

## 任务 32a：运行参数页面

- 目标：实现运行参数 diff 编辑页，仅负责白名单字段编辑与字段级错误展示。
- 前置依赖：任务 16、30b
- 涉及文件：
  - `hub/web/src/features/runtime-config/RuntimeConfigPage.tsx`
  - `hub/web/src/features/runtime-config/RuntimeConfigPage.test.tsx`
- 实现范围：
  - 页面路径 `/bots/:id/runtime-config`
  - 白名单字段下拉 + JSON 值输入；禁用 `informative_pairs`、`populate_*`、`freqai.*` 等（引用任务 16 的前端常量）
  - 提交前展示 diff（before/after 两列）
  - 后端返回 `VALIDATION_ERROR.details.field` 时在对应字段下显示 `role="alert"`
  - 关键节点必须包含：
    - `data-testid="runtime-config-field-select"`
    - `data-testid="runtime-config-json-input"`
    - `data-testid="config-diff-row-${path}"`
    - `data-testid="field-error-${field}"`
- 验证命令：
  - `cd hub/web && pnpm vitest run src/features/runtime-config/RuntimeConfigPage.test.tsx`
- 验收标准：
  - `RuntimeConfigPage_InformativePairsIsDisabled`：下拉中的 `informative_pairs` option 带 `disabled` 属性
  - `RuntimeConfigPage_SubmitShowsDiff`：后端返回 `data.diff=[{path:"timeframe",before:"5m",after:"15m"}]` → `getByTestId("config-diff-row-timeframe")` 文本精确包含 `"5m"` 与 `"15m"`
  - `RuntimeConfigPage_BackendValidationMapsToField`：`error.details.field=="minimal_roi"` → `getByTestId("field-error-minimal_roi")` 存在，且文本精确包含 `"minimal_roi"`
  - `RuntimeConfigPage_InvalidJSON_DisablesSubmit`：JSON 输入非法时，提交按钮 `data-testid="runtime-config-submit"` 带 `disabled`
- 建议提交：`feat(web): 增加运行参数页面`

## 任务 32b：回测列表页面

- 目标：实现回测列表页，仅负责展示列表与跳转详情。
- 前置依赖：任务 24、30b
- 涉及文件：
  - `hub/web/src/features/backtests/BacktestsPage.tsx`
  - `hub/web/src/features/backtests/BacktestsPage.test.tsx`
- 实现范围：
  - 页面路径 `/backtests`
  - 列表列：`task_id`、`strategy`、`status`、`publishable`
  - 每行点击后跳转 `/backtests/{task_id}`
  - 关键节点必须包含：
    - `data-testid="backtest-row-${task_id}"`
    - `data-testid="backtest-status-${task_id}"`
    - `data-testid="backtest-empty"`
- 验证命令：
  - `cd hub/web && pnpm vitest run src/features/backtests/BacktestsPage.test.tsx`
- 验收标准：
  - `BacktestsPage_RendersRowsAndStatusBadge`：mock 2 条记录 → DOM 中存在 `backtest-row-task-1`，且 `backtest-status-task-1` 文本精确等于 `"completed"`
  - `BacktestsPage_RowClickNavigatesToDetail`：点击 `backtest-row-task-1` 后，router 当前路径精确等于 `"/backtests/task-1"`
  - `BacktestsPage_EmptyStateVisibleWhenNoRows`：接口返回空数组时，`getByTestId("backtest-empty")` 文本精确等于 `"暂无回测任务"`
- 建议提交：`feat(web): 增加回测列表页面`

## 任务 32c：回测详情页面

- 目标：实现回测详情页，负责 publishability、质量闸门、override 与 dry-run 发布入口。
- 前置依赖：任务 25a、25b、30b、32b
- 涉及文件：
  - `hub/web/src/features/backtests/BacktestDetailPage.tsx`
  - `hub/web/src/features/backtests/BacktestDetailPage.test.tsx`
- 实现范围：
  - 页面路径 `/backtests/:taskId`
  - 展示 `publishability.status` 与 `reason`
  - 展示每个 quality gate（`lookahead` / `recursive`）：`status`、`coverage_pct`、override 按钮（仅 admin）
  - 点击 `publish dry-run`：弹确认对话框；成功后跳转 `/deployments/:id`
  - 关键节点必须包含：
    - `data-testid="publishability-status"`
    - `data-testid="publishability-reason"`
    - `data-testid="gate-lookahead-status"`
    - `data-testid="gate-recursive-status"`
    - `data-testid="publish-dry-run"`
    - `data-testid="gate-override-lookahead"`
- 验证命令：
  - `cd hub/web && pnpm vitest run src/features/backtests/BacktestDetailPage.test.tsx`
- 验收标准：
  - `BacktestDetailPage_RendersPublishability`：`publishability.status=="not_publishable"`、`reason=="quality_gate_failed"` → 两个 testid 文本精确匹配
  - `BacktestDetailPage_PublishButton_DisabledWhenNotPublishable`：`publishability.status=="not_publishable"` 时，`publish-dry-run` 带 `disabled`，且点击后 `POST /publish/dry-run` 调用次数保持 0
  - `BacktestDetailPage_OverrideVisibleOnlyForAdmin`：`useAuth().user.role=="viewer"` → `queryByTestId("gate-override-lookahead")==null`
  - `BacktestDetailPage_PublishSuccessNavigatesToDeployment`：点击确认后返回 `{data:{deployment_id:"dep-1"}}` → router 当前路径精确等于 `"/deployments/dep-1"`
- 建议提交：`feat(web): 增加回测详情页面`

## 任务 33a：部署列表页面

- 目标：实现部署历史列表页，仅负责 mode tab 与列表展示。
- 前置依赖：任务 27、28、30b
- 涉及文件：
  - `hub/web/src/features/deployments/DeploymentsPage.tsx`
  - `hub/web/src/features/deployments/DeploymentsPage.test.tsx`
- 实现范围：
  - 页面路径 `/deployments`
  - tab：`dry_run` / `live`
  - 列：`deployment_id`、`target_bot`、`launch_manifest_id`、`drift_status`、`created_at`、`created_by`
  - 点击行跳转 `/deployments/{deployment_id}`
  - 关键节点必须包含：
    - `data-testid="deployments-tab-dry-run"`
    - `data-testid="deployments-tab-live"`
    - `data-testid="deployment-row-${deployment_id}"`
    - `data-testid="deployments-empty"`
- 验证命令：
  - `cd hub/web && pnpm vitest run src/features/deployments/DeploymentsPage.test.tsx`
- 验收标准：
  - `DeploymentsPage_TabFilter`：切换到 `live` tab 时，请求 URL 精确包含 `mode=live`
  - `DeploymentsPage_RendersRows`：mock 返回 `deployment_id:"dep-1"` → DOM 中存在 `deployment-row-dep-1`
  - `DeploymentsPage_EmptyStateVisibleWhenNoRows`：接口返回空数组 → `getByTestId("deployments-empty")` 文本精确等于 `"暂无部署记录"`
- 建议提交：`feat(web): 增加部署列表页面`

## 任务 33b：部署详情页面

- 目标：实现部署详情页，仅负责展示 launch manifest 关键字段与 drift 横幅。
- 前置依赖：任务 27、28、33a
- 涉及文件：
  - `hub/web/src/features/deployments/DeploymentDetailPage.tsx`
  - `hub/web/src/features/deployments/DeploymentDetailPage.test.tsx`
- 实现范围：
  - 页面路径 `/deployments/:id`
  - 展示 `launch_manifest` 关键字段：`config_ref`、`data_snapshot_id`、`pairlist_snapshot_id`、`image_digest`、`target_freqtrade_version`
  - `drift_status=="drift"` 时显示 `role="alert"` 的橙色横幅
  - 关键节点必须包含：
    - `data-testid="deployment-config-ref"`
    - `data-testid="deployment-data-snapshot-id"`
    - `data-testid="deployment-pairlist-snapshot-id"`
    - `data-testid="deployment-image-digest"`
    - `data-testid="deployment-target-version"`
- 验证命令：
  - `cd hub/web && pnpm vitest run src/features/deployments/DeploymentDetailPage.test.tsx`
- 验收标准：
  - `DeploymentDetailPage_RendersManifestFields`：mock 返回 `config_ref:"cfg-1"`、`image_digest:"sha256:abc"` → 对应 testid 文本精确匹配
  - `DeploymentDetailPage_DriftBannerVisibleWhenDrift`：`drift_status=="drift"` → 存在 `role="alert"`，且文本精确包含 `"检测到配置漂移"`
  - `DeploymentDetailPage_NoBannerWhenNoDrift`：`drift_status=="no_drift"` → `queryByRole("alert")==null`
- 建议提交：`feat(web): 增加部署详情页面`

## 任务 33c：FreqAI 页面

- 目标：实现 FreqAI 条件能力展示页。
- 前置依赖：任务 29、30b
- 涉及文件：
  - `hub/web/src/features/freqai/FreqAIPage.tsx`
  - `hub/web/src/features/freqai/FreqAIPage.test.tsx`
- 实现范围：
  - 入口路径 `/bots/:id/freqai`
  - 请求 `/bots/{id}/freqai/summary`
  - `error.code=="FEATURE_NOT_ENABLED"` → 显示空态 `"本 Bot 未启用 FreqAI"`
  - 启用时展示 `live_retrain_hours`、`identifier`、`target_columns`
  - **不渲染** `%*` 特征列；仅展示 `target_columns`
  - 关键节点必须包含：
    - `data-testid="freqai-empty"`
    - `data-testid="freqai-live-retrain-hours"`
    - `data-testid="freqai-identifier"`
    - `data-testid="freqai-target-column-${index}"`
- 验证命令：
  - `cd hub/web && pnpm vitest run src/features/freqai/FreqAIPage.test.tsx`
- 验收标准：
  - `FreqAIPage_ShowsEmptyStateWhenDisabled`：接口返回 `FEATURE_NOT_ENABLED` → `getByTestId("freqai-empty")` 文本精确等于 `"本 Bot 未启用 FreqAI"`
  - `FreqAIPage_RendersCapabilityFields`：返回 `{enabled:true,live_retrain_hours:24,identifier:"btc-1",target_columns:["&s-up"]}` → 三个字段的 DOM 文本精确匹配
  - `FreqAIPage_DoesNotRenderPercentColumns`：响应同时含 `feature_columns:["%-rsi"]` → 页面全文本不包含 `"%-rsi"`
- 建议提交：`feat(web): 增加 freqai 页面`

## 任务 34a：后端集成测试（监控 + 发布链路）

- 目标：端到端集成测试，覆盖监控链路与 dry-run 发布主链路。
- 前置依赖：任务 15b、25b、28
- 涉及文件：
  - `hub/test/integration/gateway_monitoring_test.go`
  - `hub/test/integration/backtest_publish_test.go`
  - `hub/test/integration/helpers.go`（共享 `testcontainers-go` 启动 Postgres/Redis/MinIO）
- 实现范围：
  - `gateway_monitoring_test.go`
    - 启动：Postgres + Redis + MinIO + 2 个 fake freqtrade HTTP/WS server（`httptest`）
    - 流程：注册 bot → WS 建立订阅 → fake freqtrade 推送 entry 事件 → 客户端应在 2s 内收到
    - 故障流：杀掉当前 owner gateway → 另一副本在 60s 内接管并继续扇出新事件
  - `backtest_publish_test.go`
    - 流程：冻结 pairlist → 创建 data_snapshot → 插入 fake data-worker 标记 ready → enqueue backtest task → worker 运行完（桩 exec 直接生成 `report.zip` / `meta.json`）→ 发起 `lookahead` + `recursive`，均 passed → 评估 publishable → `POST /publish/dry-run`
    - `POST /publish/dry-run` 使用 mock `ShowConfig` 返回一致配置，断言 `drift_status=="no_drift"`
- 验证命令：
  - `cd hub && go test -tags=integration ./test/integration/... -v -timeout 300s`
- 验收标准：
  - `TestGatewayMonitoring_EndToEnd_EventArrivesWithin2s`：客户端在 2s 内收到 `type=="entry"`、`bot_id` 精确匹配、`event_seq==1`
  - `TestGatewayMonitoring_OwnerFailoverWithin60s`：切主后 60s 内收到新事件，且新事件 `event_seq==old+1`
  - `TestBacktestPublishLink_HappyPath_DeploysDryRun`：`GET /deployments?bot_id=...&mode=dry_run` 返回 1 条，且首条记录 `drift_status=="no_drift"`
  - `TestBacktestPublishLink_DataNotReady_BlocksPublish`：当 `data_snapshots.status=="preparing"` 时，`POST /publish/dry-run` 返回 409，响应 `error.code=="BACKTEST_NOT_PUBLISHABLE"`
- 建议提交：`test(hub): 增加集成测试链路`

## 任务 34b：前端 Playwright 冒烟

- 目标：补齐前端端到端冒烟，不包含运维文档。
- 前置依赖：任务 31a、31b、31c、32a、32b、32c、33a、33b、33c、34a
- 涉及文件：
  - `hub/web/playwright.config.ts`
  - `hub/web/tests/dashboard.spec.ts`
  - `hub/web/tests/backtests.spec.ts`
  - `hub/web/tests/deployments.spec.ts`
- 实现范围：
  - Playwright 对接后端 integration env（通过 `API_BASE_URL` 环境变量指向 compose 起的服务）
  - 用例涵盖：
    - 登录 → Dashboard 显示至少 1 行 bot
    - Bot 详情 → websocket 建立并展示状态
    - Backtest 列表 → 进入详情后展示 publishability
    - Deployments → 切换 live tab
- 验证命令：
  - `cd hub/web && pnpm exec playwright test`
- 验收标准：
  - `PW_DashboardShowsAtLeastOneBot`：登录后 5s 内出现至少 1 个 `[data-testid^="bot-row-"]`
  - `PW_BotDetail_WS_ReceivesWithin5s`：进入 `/bots/{id}` 后 5s 内出现 `[data-testid="bot-status"]`，且文本不为空
  - `PW_BacktestDetail_ShowsPublishabilityBadge`：进入 `/backtests/{taskId}` 后 `[data-testid="publishability-status"]` 可见
  - `PW_Deployments_TabFilterWorks`：点击 `[data-testid="deployments-tab-live"]` 后 URL 查询串精确包含 `mode=live`
- 建议提交：`test(web): 增加 playwright 冒烟`

## 任务 34c：运维 runbook

- 目标：补齐本地开发与排障 runbook，不包含前端自动化。
- 前置依赖：任务 34a
- 涉及文件：
  - `hub/deploy/README.md`
  - `hub/deploy/runbook_test.go`
- 实现范围：
  - `README.md` 必备章节：
    - `## 启动`
    - `## 迁移`
    - `## 本地运行`
    - `## 排障`
  - `## 启动` 必须包含：
    - `docker compose -f hub/deploy/docker-compose.dev.yml up -d`
  - `## 迁移` 必须包含：
    - `make -C hub migrate`
  - `## 本地运行` 必须包含：
    - `make -C hub run-hub`
    - `pnpm -C hub/web dev`
  - `## 排障` 必须至少覆盖：
    - Gateway owner 锁
    - WS 重连
    - 回测 worker 租约过期
    - S3 访问权限
  - `runbook_test.go` 仅做静态文件检查，不启动外部依赖
- 验证命令：
  - `cd hub && go test ./deploy -run TestRunbook_RequiredSectionsExist -v`
- 验收标准：
  - `TestRunbook_RequiredSectionsExist`：四个一级章节标题全部存在
  - `TestRunbook_ContainsStartupCommands`：文档正文精确包含 `docker compose -f hub/deploy/docker-compose.dev.yml up -d` 与 `make -C hub run-hub`
  - `TestRunbook_TroubleshootingTopicsExist`：排障章节精确包含 `Gateway owner 锁`、`WS 重连`、`回测 worker 租约过期`、`S3 访问权限`
- 建议提交：`docs(hub): 增加运维 runbook`

---

## 6. 任务依赖图

任务编号按执行顺序排列；子任务（如 `04a/04b/04c`）必须按字母顺序执行。下图展示主要依赖关系（省略 `00` 仓库布局，默认所有任务依赖 `00`）。

```text
基础设施与共享库
  00 --> 01
  00 --> 02
  01 + 02 --> 03 --> 03b

认证与平台能力
  01 --> 04a --> 04b --> 04c
  04c + 03 --> 05a --> 05b --> 05c
  04c --> 06 --> 07
  05c + 07 --> 08
  05c + 07 --> 09

Bot 接入与监控
  05c + 06 + 09 --> 10
  10 + 07 + 12b --> 10b
  10 + 05b      --> 11 --> 12a --> 12b
  07 + 10 + 12b --> 13a --> 13b
  04a～04c + 05a～05c + 06～09 + 10 + 13a + 13b --> 13c
  05b + 10      --> 14
  14 + 12b      --> 15a --> 15b

配置治理
  04c + 13a               --> 16
  05c + 09 + 16           --> 17a --> 17b
  17b 依赖 12b

数据与 Worker 平台
  05c + 12b        --> 18 --> 19
  18 + 19 + 17a + 07 --> 19b
  08 + 19          --> 20 --> 21a --> 21b
  19 + 21b         --> 22
  19 + 21b + 17a   --> 23
  23 + 05c         --> 24
  20 + 21b + 24 + 07 --> 24b
  21b + 24         --> 25a-i --> 25a-ii --> 25b

发布与扩展能力
  17a + 25b        --> 26 --> 27 --> 28
  12b + 13a        --> 29

前端（依赖 02 + 06/07 + 后端对应端点）
  02 + 06 + 07     --> 30a --> 30b
  13b + 30b        --> 31a
  15b + 30a + 30b  --> 31b
  13a + 31b        --> 31c
  16 + 30b         --> 32a
  24b + 30b        --> 32b
  25a-ii + 25b + 30b + 32b --> 32c
  27 + 28 + 30b    --> 33a
  27 + 28 + 33a    --> 33b
  29 + 30b         --> 33c

收尾
  15b + 25b + 28   --> 34a
  31a + 31b + 31c + 32a + 32b + 32c + 33a + 33b + 33c + 34a --> 34b
  34a --> 34c
```

---

## 7. 里程碑验收标准

每个里程碑给出**客观判据**（引用子任务的验收测试名），只要对应测试全绿即视为里程碑达成。

### M1 聚合与监控（任务 00–15b）

判据：

- `TestRequestIDMiddleware_SetsHeader`（04c）通过
- `TestBotSession_*` 系列（11）通过
- `TestFreqtradeClient_Returns401AsBotAuthExpired`（12a）通过
- `TestFreqtradeClient_StatusReturnsParsedTrades`（12b）通过
- `TestListBots_Returns200WithFields`（13a）通过
- `TestAggregateOpenTrades_MergesPerBot`（13b）通过
- `TestGatewayStartsAndResponds`（13c）通过
- `TestGetBot_Returns200WithoutCredentials`（10b）通过
- `TestLease_AcquireExclusive` + `TestLease_RenewFailsAfterExpiry`（14）通过
- `TestWSHub_LastSeqReplays`（15b）通过

### M2 运行参数与配置治理（任务 16–17b）

判据：

- `TestValidate_RejectsInformativePairs`（16）通过
- `TestSaveConfig_Dedupe` + `TestCreateManifest_Immutable`（17a）通过
- `TestComputeDrift_DiffTimeframe_ReportsOnePath`（17b）通过

### M3 回测任务系统（任务 18–25b）

判据：

- `TestFreezeStatic_Dedupe`（18）通过
- `TestStartupBuffer_MultiTF_UsesRatio` + `TestStartupBuffer_5m_201_CeilRounding`（19）通过
- `TestDataSnapshotHandler_CreateReturns201`（19b）通过
- `TestClaim_ExclusiveBetweenWorkers` + `TestRequeueExpired_MovesBackToQueued`（20）通过
- `TestEvents_IdempotentBySeq`（21b）通过
- `TestRunOnce_MarksSnapshotReadyOnSuccess`（22）通过
- `TestRunOnce_RejectsIfDataNotReady` + `TestRunOnce_PublishableRequiresCacheNone`（23）通过
- `TestUpload_IndexesRow`（24）通过
- `TestBacktestHandler_CreateReturns201`（24b）通过
- `TestEnqueueLookahead_CreatesGateRow`（25a-i）通过
- `TestLookahead_CoverageBelow50_MarksUnverified`（25a-ii）通过
- `TestPublishability_DataNotReady_BlocksEvenIfGatePassed` + `TestPublishability_DynamicPairlist_Blocks`（25b）通过

### M4 发布与 FreqAI（任务 26–29）

判据：

- `TestCreate_EnforcesModeCheck`（26）通过
- `TestPublishDryRun_PersistsDriftStatus` + `TestPublishDryRun_IdempotentBySameKey`（27）通过
- `TestPublishLive_NoPriorDryRun_Returns409` + `TestPublishLive_AuditsAdminActor`（28）通过
- `TestHandlerSummary_Disabled_Returns409`（29）通过

### M5 前端（任务 30a–33c）

判据：

- `client.ts_ParsesBackendError`（30a）通过
- `AuthStore_DoesNotPersistBotTokens`（30b）通过
- `DashboardPage_RendersAggregateCards`（31a）通过
- `WSClient_ReconnectsWithLastSeq`（31b）通过
- `BotDetailPage_WSUpdateTriggersRefetch`（31c）通过
- `RuntimeConfigPage_InformativePairsIsDisabled`（32a）通过
- `BacktestsPage_RowClickNavigatesToDetail`（32b）通过
- `BacktestDetailPage_PublishButton_DisabledWhenNotPublishable`（32c）通过
- `DeploymentsPage_TabFilter`（33a）通过
- `DeploymentDetailPage_DriftBannerVisibleWhenDrift`（33b）通过
- `FreqAIPage_ShowsEmptyStateWhenDisabled`（33c）通过

### M6 集成与运维（任务 34a–34c）

判据：

- `TestGatewayMonitoring_EndToEnd_EventArrivesWithin2s`（34a）通过
- `TestGatewayMonitoring_OwnerFailoverWithin60s`（34a）通过
- `TestBacktestPublishLink_HappyPath_DeploysDryRun`（34a）通过
- `PW_BacktestDetail_ShowsPublishabilityBadge`（34b）通过
- `TestRunbook_RequiredSectionsExist`（34c）通过
- `TestRunbook_ContainsStartupCommands`（34c）通过

---

## 8. 全局完成清单

- [ ] 任务 00–03b 完成，产出仓库布局、Go/TS 骨架、Docker 依赖、Makefile
- [ ] 任务 04a–09 完成，产出 Hub 认证、RBAC、幂等、审计链基础设施
- [ ] 任务 10–15b 完成，Bot 注册表、CRUD + Actions、12a/12b 已验证客户端、Session、13a/13b 监控 API、13c Gateway 组装、WS Hub 全链路可用
- [ ] 任务 16–17b 完成，运行参数白名单 + 配置快照 + Launch Manifest + Drift 检测闭环
- [ ] 任务 18–25b 完成，pairlist/data snapshot + 19b 只读 handler、Worker 协议、data-worker、backtest-worker、产物索引、24b 公共 API、质量闸门、publishability 判定闭环
- [ ] 任务 26–29 完成，dry-run/live 发布分离且均可审计；FreqAI summary 检测仅在 enabled 时暴露；其余 3 个 FreqAI 端点明确推迟至 v1.1
- [ ] 任务 30a–33c 完成，前端 shell、登录、Dashboard、WS 客户端、Bot 详情、运行参数、回测列表、回测详情、部署列表、部署详情、FreqAI 页面均可运行并带有 vitest 覆盖
- [ ] 任务 34a–34c 完成，集成测试 + Playwright 冒烟 + 运维 runbook 全部可执行
- [ ] 全部 §7 中引用的测试用例在一次 CI 流水线中同时变绿

---

## 9. 自检

### 9.1 计划是否可被中等强度模型"按名执行"

- 每个任务包含：目标、前置、涉及文件、DDL（如涉及）、函数签名或 API 契约、验证命令、带名验收标准、建议提交信息
- 曾经超过 6 个验收点或涉及多个子模块的任务已被拆分（04→04a/b/c；05→05a/b/c；10→10/10b；12→12a/12b；13→13a/13b/13c；15→15a/b；17→17a/b；19→19/19b；21→21a/b；24→24/24b；25→25a-i/25a-ii/25b；30→30a/b；31→31a/b/c；32→32a/b/c；33→33a/b/c；34→34a/b/c）
- 所有外部技术栈（HTTP 库、ORM、JWT、WebSocket、加密、密钥管理、前端依赖、测试工具）在 §3 中强制固定
- 所有共享代码签名（`APIError`、`AEAD`、`Clock`、`Role`、`Idempotency`）在 §4 中一次性定义，后续任务引用

### 9.2 客观判据是否 ≥ 3 条/任务

- 每个任务的验收标准至少 3 条，均以测试函数名 + 简短断言描述形式给出，可直接映射到 Go 或 TS 测试文件
- 全局里程碑判据（§7）也均以具体测试名组织，而非模糊描述

### 9.3 Placeholder 检查

- 无 `TODO`
- 无 `TBD`
- 无"后续补齐"

### 9.4 已知可选优化（**不影响计划可执行性**）

- OpenAPI schema 文件、监控指标（Prometheus 指标命名）、告警规则（PagerDuty/Alertmanager）未列入任务；若后续需要，可在任务 34c 之后追加任务 35 专门处理，不阻塞主干
- 负载与压力测试未列入；若需要，可追加任务 36
- 国际化（i18n）未列入；计划默认单语（中文）UI，后续可追加任务 37
- FreqAI 剩余 3 个端点（`predictions`、`training`、`features`）明确推迼至 v1.1；设计文档侧已标注为 Optional，不阻塞主干
