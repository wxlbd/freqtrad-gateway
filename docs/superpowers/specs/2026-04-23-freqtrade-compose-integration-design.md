# Freqtrade 与 Hub 单一 Docker Compose 双模式集成设计

> **版本**: v1.0  
> **日期**: 2026-04-23  
> **状态**: 待用户审阅  
> **事实来源**: 当前仓库代码、当前仓库内现有 compose/README/Makefile

---

## 1. 目标与边界

### 1.1 目标

本设计为当前仓库提供一套统一的 Docker Compose 编排，使以下组件可以作为一个完整开发栈启动：

- `freqtrade` 交易实例
- `hub-gateway`
- `hub-data-worker`
- `hub-backtest-worker`
- `hub-web`
- `postgres`
- `redis`
- `minio`

同时保留两种运行模式：

- **基础模式**：稳定、可重复、适合“一键拉起整套服务”
- **开发模式**：在基础模式之上覆盖源码挂载与热更新能力

### 1.2 成功标准

启动完成后应满足：

- `docker compose up --build` 可以拉起整套基础栈
- `docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build` 可以拉起开发栈
- 数据库迁移、MinIO bucket 初始化、默认管理员初始化、默认 bot 初始化均由编排自动完成
- Hub Web 能直接登录并通过同域 `/api/hub` 与 WebSocket 访问 Gateway
- Hub 启动后能看到一个已预注册的 `freqtrade` bot，而不是要求首次手工录入

### 1.3 非目标

本设计不解决以下问题：

- 不把当前仓库直接设计为生产级高可用编排
- 不在本次范围内引入多 bot 模板化部署
- 不补齐当前仓库尚不存在的 `validation-worker` 可执行入口
- 不把策略管理、交易所凭据管理或发布流程扩展成自动化生产系统

---

## 2. 当前仓库已验证现状

### 2.1 已存在的启动面

当前仓库存在两套彼此独立的编排入口：

- 根目录 [docker-compose.yml](/Users/wxl/GolandProjects/freqtrade/docker-compose.yml:1) 仅包含 `freqtrade`
- [hub/deploy/docker-compose.dev.yml](/Users/wxl/GolandProjects/freqtrade/hub/deploy/docker-compose.dev.yml:1) 仅包含 `postgres`、`redis`、`minio`、`minio-init`

当前不存在一个覆盖 `freqtrade + hub + hub 依赖 + web` 的统一编排。

### 2.2 已存在的应用入口

当前 `hub` 仅存在以下可执行入口：

- [hub/cmd/gateway/main.go](/Users/wxl/GolandProjects/freqtrade/hub/cmd/gateway/main.go:1)
- [hub/cmd/data-worker/main.go](/Users/wxl/GolandProjects/freqtrade/hub/cmd/data-worker/main.go:1)
- [hub/cmd/backtest-worker/main.go](/Users/wxl/GolandProjects/freqtrade/hub/cmd/backtest-worker/main.go:1)

当前不存在独立的：

- `cmd/migrate`
- `cmd/seed-user`
- `cmd/seed-bot`
- `cmd/validation-worker`

### 2.3 已验证的编排缺口

- [hub/Makefile](/Users/wxl/GolandProjects/freqtrade/hub/Makefile:1) 的 `migrate` 当前调用 `go run ./cmd/gateway migrate`，但 [hub/cmd/gateway/main.go](/Users/wxl/GolandProjects/freqtrade/hub/cmd/gateway/main.go:1) 会在启动时无条件执行迁移，然后继续启动 HTTP 服务；本设计要求把迁移抽成独立入口，并从 gateway 启动链路中移除自动迁移
- [hub/internal/platform/config/config.go](/Users/wxl/GolandProjects/freqtrade/hub/internal/platform/config/config.go:1) 只读取进程环境变量，不会自动加载 `.env`
- [hub/cmd/data-worker/main.go](/Users/wxl/GolandProjects/freqtrade/hub/cmd/data-worker/main.go:1) 与 [hub/cmd/backtest-worker/main.go](/Users/wxl/GolandProjects/freqtrade/hub/cmd/backtest-worker/main.go:1) 都直接执行本机 `freqtrade` CLI
- [hub/web/src/lib/api/client.ts](/Users/wxl/GolandProjects/freqtrade/hub/web/src/lib/api/client.ts:1) 与 [hub/web/src/lib/ws/client.ts](/Users/wxl/GolandProjects/freqtrade/hub/web/src/lib/ws/client.ts:1) 使用相对路径 `/api/hub/...`，说明基础模式必须提供反向代理层
- 当前 `user_data/` 目录为空，仓库内未提供可直接运行的 Freqtrade 配置与策略资产

### 2.4 已验证的 Hub Bot 注册能力

当前仓库已经具备完整的 bot 注册服务层：

- [hub/internal/bots/service.go](/Users/wxl/GolandProjects/freqtrade/hub/internal/bots/service.go:1) 可使用 `HUB_MASTER_KEY` 对 bot 凭据进行加密存储
- [hub/internal/bots/handler.go](/Users/wxl/GolandProjects/freqtrade/hub/internal/bots/handler.go:1) 暴露了注册接口

因此，“通过一次性 seed 任务自动创建默认 bot”在当前代码边界内是可行的，不需要走手工 UI 初始化。

---

## 3. 方案比较

### 3.1 方案 A：`docker-compose.yml` + `docker-compose.dev.yml`

这是推荐方案。

优点：

- 基础模式与开发模式职责边界清晰
- 稳定运行定义与开发热更新定义不互相污染
- 可以让基础文件保持“可部署的最小闭环”，开发差异集中在 override

缺点：

- 需要维护两份 compose 文件

### 3.2 方案 B：`docker-compose.yml` + `docker-compose.prod.yml`

不推荐。

原因：

- 当前仓库更缺的是稳定的统一基础编排，而不是“先做 dev、再补 prod”
- 以开发定义作为 base，后续容易把临时行为带入默认启动面

### 3.3 方案 C：单文件 + `profiles`

不推荐。

原因：

- Go 服务、worker、静态 web、Vite dev server、初始化任务和可选服务会挤进一份 YAML
- 条件分支过多后，维护成本显著上升

### 3.4 结论

采用 **方案 A**：

- `docker-compose.yml`：稳定基线
- `docker-compose.dev.yml`：开发覆盖层

---

## 4. 总体设计

### 4.1 文件结构

本设计最终产物包含：

- `/Users/wxl/GolandProjects/freqtrade/docker-compose.yml`
- `/Users/wxl/GolandProjects/freqtrade/docker-compose.dev.yml`
- `/Users/wxl/GolandProjects/freqtrade/.env.example`
- `/Users/wxl/GolandProjects/freqtrade/.gitignore` 更新，显式忽略根目录 `.env`
- `/Users/wxl/GolandProjects/freqtrade/user_data/config.json`
- `/Users/wxl/GolandProjects/freqtrade/user_data/strategies/ComposeSampleStrategy.py`
- `/Users/wxl/GolandProjects/freqtrade/hub/deploy/docker/Dockerfile.go`
- `/Users/wxl/GolandProjects/freqtrade/hub/deploy/docker/Dockerfile.worker`
- `/Users/wxl/GolandProjects/freqtrade/hub/deploy/docker/Dockerfile.web`
- `/Users/wxl/GolandProjects/freqtrade/hub/deploy/nginx/default.conf`

以及新增的一次性入口：

- `/Users/wxl/GolandProjects/freqtrade/hub/cmd/migrate/main.go`
- `/Users/wxl/GolandProjects/freqtrade/hub/cmd/seed-user/main.go`
- `/Users/wxl/GolandProjects/freqtrade/hub/cmd/seed-bot/main.go`

### 4.2 服务拓扑

| 服务名 | 类型 | 作用 |
|---|---|---|
| `postgres` | 长驻 | Hub 主数据库 |
| `redis` | 长驻 | 事件与租约 |
| `minio` | 长驻 | 产物对象存储 |
| `minio-init` | 一次性 | 创建 `hub-artifacts` bucket |
| `hub-migrate` | 一次性 | 执行数据库迁移 |
| `hub-seed-user` | 一次性 | 创建或更新默认管理员 |
| `freqtrade` | 长驻 | 交易执行实例 |
| `hub-seed-bot` | 一次性 | 校验并注册默认 `freqtrade` bot |
| `hub-gateway` | 长驻 | Hub API 与 WS 网关 |
| `hub-data-worker` | 长驻 | 数据下载任务执行器 |
| `hub-backtest-worker` | 长驻 | 回测任务执行器 |
| `hub-web` | 长驻 | 静态 Web + `/api/hub` 反向代理 |

`validation-worker` 明确不纳入本次编排，因为当前仓库没有对应命令入口。

### 4.3 架构原则

- 容器间一律通过服务名通信，不使用 `localhost`
- 初始化任务必须独立成一次性服务，不能依赖“某个长驻服务顺便做初始化”
- Web 基础模式必须通过反向代理同域访问 Gateway
- worker 运行镜像必须自带 `freqtrade` CLI
- `hub-migrate` 是数据库迁移唯一入口；gateway 启动链路不再执行迁移
- Compose 内置的默认账号与默认 bot 仅面向当前本地开发编排，不宣称为生产安全方案

---

## 5. 镜像拆分策略

### 5.1 `hub-go-runtime`

用途：

- `hub-gateway`
- `hub-migrate`
- `hub-seed-user`
- `hub-seed-bot`

设计：

- 基于 Go 多阶段构建
- 产出多个小型二进制
- 不包含 `freqtrade` CLI
- 运行时基础镜像锁定为 `alpine`，确保 BusyBox `wget` 可用于 compose 健康检查探针

原因：

- Gateway 与两个 seed/migrate 任务不需要 Freqtrade CLI
- 保持基础镜像职责单一，减少不必要耦合

### 5.2 `hub-worker-runtime`

用途：

- `hub-data-worker`
- `hub-backtest-worker`

镜像设计：

- 基于 `freqtradeorg/freqtrade:stable` 扩展
- 拷入 Go worker 二进制（`CGO_ENABLED=0` 静态编译）
- 复用镜像内现成的 `freqtrade` 命令
- 使用独立命名卷 `hub_worker_user_data` 挂载到 worker 容器内的 `/freqtrade/user_data`
- 不共享根目录 `./user_data`；bot 运行态目录与 worker 运行态目录严格分离

目录与数据隔离约束：

- `data-worker` 只向 `hub_worker_user_data` 写数据，不写 bot 容器的配置目录
- `DatadirRef` 在 worker 侧统一解析为 `/freqtrade/user_data/data/<sanitized(DatadirRef)>`，禁止路径穿越（必须拒绝 `..`、绝对路径、符号链接）
- `data-worker` 调用 `freqtrade download-data` 时使用上述绝对目录
- `backtest-worker` 从对象存储读取 `strategy_ref` / `config_ref`：strategy 落地到 `/freqtrade/user_data/strategies/<task_id>/`，config 落地到 Go `os.MkdirTemp` 创建的临时目录；调用 `freqtrade backtesting --userdir /freqtrade/user_data --datadir /freqtrade/user_data/data/<sanitized(DatadirRef)>` 执行
- task 结束后，worker 必须清理 `strategies/<task_id>/` 与本次任务的临时目录，不得在 worker 命名卷内累积 strategy 残留

所需 hub Go 代码改动（本次范围内，见 §13.1）：

- [hub/internal/data/worker.go](/Users/wxl/GolandProjects/freqtrade/hub/internal/data/worker.go:1)：
  - 将 `DataSyncPayload.DataDir` 语义改为 `DatadirRef`（保留 JSON tag `data_dir` 以兼容既有入队数据）
  - 新增 sanitize 与绝对路径解析，替换 `--datadir` 参数值，拒绝穿越路径
- [hub/internal/backtests/worker.go](/Users/wxl/GolandProjects/freqtrade/hub/internal/backtests/worker.go:1)：
  - 将 strategy 物化目标从 `os.MkdirTemp` 改为 `/freqtrade/user_data/strategies/<task_id>/`
  - CLI args 追加 `--userdir /freqtrade/user_data` 与 `--datadir /freqtrade/user_data/data/<sanitized(DatadirRef)>`
  - 新增任务结束后对 strategy 目录与临时目录的清理
  - `BacktestPayload` 追加 `DatadirRef` 字段（向后兼容：字段缺失时维持现行行为或按 fail-fast 拒绝，落地时在实现中明确）

原因：

- 当前 worker 通过进程调用 `freqtrade` CLI，而不是调用容器外服务
- 只有把 worker 与 CLI 放在同一镜像、同一文件系统视图里，`--userdir` 与 `--datadir` 才能定位到正确的 strategy 与历史数据
- 当前 worker 代码既没有路径 sanitize，也没有 `--userdir`，落地前必须补齐以满足隔离约束
- 当前 `hub` 代码并未定义 bot 的 `./user_data` 与 worker 的数据目录复用规则，因此必须在编排层明确隔离，避免回测和下载任务污染 bot 运行配置

### 5.3 `hub-web-runtime`

用途：

- 基础模式下承载前端静态资源与反向代理

设计：

- 第一阶段用 Node 构建 `hub/web`
- 第二阶段用 Nginx 提供静态文件
- 同时反代：
  - `/api/hub/v1/` -> `http://hub-gateway:8081`
  - WebSocket `/api/hub/v1/ws` -> `http://hub-gateway:8081`
- 显式拒绝 `/api/hub/internal/`

原因：

- 当前前端代码写死相对路径，基础模式必须由同域入口承接 API 与 WS
- worker-only 内部接口不应通过浏览器同域入口暴露

### 5.4 `freqtrade`

用途：

- 作为独立交易 bot 容器运行

设计：

- 继续使用官方镜像
- 挂载仓库内 `user_data/`
- 启动命令由仓库内配置文件明确给出，不再依赖“镜像里可能存在的样例配置”
- `freqtrade` 服务健康检查统一使用 `GET /api/v1/ping`
- compose `healthcheck.test` 使用镜像内自带的 Python：`python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8080/api/v1/ping').read()"`（freqtrade 官方镜像不保证 `wget`/`curl` 存在，但一定带 Python）

---

## 6. 初始化与启动链路

### 6.1 启动顺序

```mermaid
flowchart TD
  A[postgres redis minio] --> B[minio-init]
  A --> C[hub-migrate]
  B --> D[hub-seed-user]
  C --> D
  A --> E[freqtrade]
  D --> F[hub-seed-bot]
  E --> F
  C --> G[hub-gateway]
  C --> H[hub-data-worker]
  C --> I[hub-backtest-worker]
  G --> J[hub-web]
```

### 6.2 具体约束

- `minio-init` 必须在 `minio` 健康后启动
- `hub-migrate` 必须在 `postgres` 健康后启动
- `hub-seed-user` 必须在 `hub-migrate` 成功后启动
- `hub-seed-bot` 必须在以下条件成立后启动：
  - `hub-migrate` 成功
  - `hub-seed-user` 成功
  - `freqtrade` 的 `/api/v1/ping` 健康检查通过
- `hub-gateway`、两个 worker 必须依赖 `hub-migrate` 成功
- `hub-web` 必须依赖 `hub-gateway` 可用
- `hub-gateway` 不依赖 `hub-seed-bot`；bot 初始化失败不应阻塞平台基础控制面启动

### 6.3 为什么不让 `hub-gateway` 顺便做 seed

原因有三点：

- 初始化动作与长驻服务职责不同
- 一次性任务失败时，必须得到清晰失败信号，而不是被长驻服务重启掩盖
- 后续如果需要单独重跑 seed，可以直接运行一次性服务，而不影响网关生命周期

### 6.4 迁移唯一入口

本设计明确要求：

- 新增 `cmd/migrate`
- `hub-migrate` 成为数据库迁移唯一入口
- 从 `hub-gateway` 启动链路中移除内嵌 `postgres.Migrate(...)`
- [hub/Makefile](/Users/wxl/GolandProjects/freqtrade/hub/Makefile:1) 的 `migrate` 与 `run-hub` 分离，避免“迁移命令顺便启动服务”

原因：

- 迁移属于一次性初始化，不应混入长驻进程生命周期
- 避免迁移失败时被 gateway 重启语义掩盖
- 使 compose 依赖关系与本地开发命令保持一致

---

## 7. 默认管理员与默认 Bot 设计

### 7.1 默认管理员

新增 `hub-seed-user`，读取以下显式环境变量：

- `HUB_BOOTSTRAP_ADMIN_USERNAME`
- `HUB_BOOTSTRAP_ADMIN_PASSWORD`
- `HUB_BOOTSTRAP_ADMIN_ROLE`

行为定义：

- 缺少任一必填变量时直接退出失败
- 若用户不存在，则插入
- 若用户已存在，则更新密码 hash 与角色

这样做的原因是：

- 保证编排幂等
- 避免“第一次能用，第二次因用户已存在而失败”

### 7.2 默认 Bot

新增 `hub-seed-bot`，读取以下显式环境变量：

  - `HUB_BOOTSTRAP_BOT_NAME`
  - `HUB_BOOTSTRAP_BOT_MODE`
  - `HUB_BOOTSTRAP_BOT_BASE_URL`
  - `HUB_BOOTSTRAP_BOT_WS_BASE_URL`
  - `HUB_BOOTSTRAP_BOT_USERNAME`
  - `HUB_BOOTSTRAP_BOT_PASSWORD`
  - `HUB_BOOTSTRAP_BOT_WS_TOKEN`

行为定义：

- 在写入 Hub 数据库前，先向 `freqtrade` 执行最小验证：
  - `POST /api/v1/token/login`
- 登录成功即视为上游地址与凭据有效，不再依赖额外的 `/api/v1/health` 探针
- 验证失败则直接退出，不写入错误 bot 记录
- 新增 `bots.Service.UpsertByName(ctx, RegisterInput)` 作为唯一 seed 入口
- `UpsertByName` 的语义为：
  - bot 不存在：创建 bot 与 credentials
  - bot 已存在：更新 `base_url`、`ws_base_url`，并轮换加密凭据
- `hub-seed-bot` 不直接绕过 service 操作 repository，不自行实现加密逻辑

### 7.3 为什么默认启用 Bot Seed

如果只启动 `freqtrade` 容器但不自动注册到 Hub，用户首次使用仍需手工补录一遍地址与凭据，这与“整套服务一键可用”的目标不一致。

因此本设计默认包含 `hub-seed-bot`。

### 7.4 为什么必须扩展 `bots.Service`

当前 [hub/internal/bots/service.go](/Users/wxl/GolandProjects/freqtrade/hub/internal/bots/service.go:1) 中的 `Update` 只支持更新 `name`、`base_url`、`ws_base_url`，不支持凭据轮换。

因此本设计不采用“存在则跳过”的弱幂等策略，也不允许 seed 任务绕过 service 自行加密写库，而是明确要求扩展 service/repository：

- `Repository.FindByName(ctx, name)`
- `Repository.RotateCredentials(ctx, botID, creds)`
- `Service.UpsertByName(ctx, RegisterInput)`

这样才能让 compose 重启、地址变更或凭据变更都保持幂等。

---

## 8. Freqtrade 资产与配置策略

### 8.1 当前问题

当前仓库 `user_data/` 为空，因此根目录现有 `freqtrade` compose 服务并不能开箱即用。

### 8.2 设计决策

仓库内新增一套最小开发资产：

- `user_data/config.json`
- `user_data/strategies/ComposeSampleStrategy.py`

要求：

- API server 必须启用
- WebSocket 必须可用
- `dry_run` 必须硬编码为 `true`
- 配置中使用与 `hub-seed-bot` 对齐的开发凭据
- 默认交易所配置必须面向 dry-run 本地开发，不允许把真实 live 交易作为默认值
- 策略文件由仓库显式提供，不依赖官方镜像里“可能存在的样例策略”

### 8.3 边界

这些资产只用于当前 compose 集成本地环境，不承诺可直接复用为生产配置。

---

## 9. 基础模式设计

### 9.1 `docker-compose.yml` 的职责

基础模式定义：

- 全部长驻服务
- 全部一次性初始化服务
- 稳定的镜像构建与依赖顺序
- 宿主机访问端口
- 默认环境文件装载

环境变量策略：

- `docker-compose.yml` 通过 `env_file: .env` 读取本地开发配置
- `.env.example` 提供所有必填变量示例
- 根目录 `.env` 必须加入 `.gitignore`
- 缺失以下变量时必须 fail-fast：
  - `HUB_DB_URL`
  - `HUB_REDIS_URL`
  - `HUB_S3_ENDPOINT`
  - `HUB_S3_ACCESS_KEY`
  - `HUB_S3_SECRET_KEY`
  - `HUB_S3_BUCKET`
  - `HUB_JWT_SECRET`
  - `HUB_MASTER_KEY`
  - `HUB_BOOTSTRAP_ADMIN_USERNAME`
  - `HUB_BOOTSTRAP_ADMIN_PASSWORD`
  - `HUB_BOOTSTRAP_ADMIN_ROLE`
  - `HUB_BOOTSTRAP_BOT_NAME`
  - `HUB_BOOTSTRAP_BOT_MODE`
  - `HUB_BOOTSTRAP_BOT_BASE_URL`
  - `HUB_BOOTSTRAP_BOT_WS_BASE_URL`
  - `HUB_BOOTSTRAP_BOT_USERNAME`
  - `HUB_BOOTSTRAP_BOT_PASSWORD`
  - `HUB_BOOTSTRAP_BOT_WS_TOKEN`

以下变量允许有默认值，不纳入 fail-fast：

- `FREQTRADE_HOST_PORT`

### 9.2 端口策略

宿主机暴露端口统一为：

- `5173` -> `hub-web`
- `${FREQTRADE_HOST_PORT:-8080}` -> `freqtrade`
- `55432` -> `postgres`
- `56379` -> `redis`
- `59000` -> `minio API`
- `59001` -> `minio Console`

说明：

- 继续保留当前仓库文档中已经出现过的开发端口，降低迁移成本
- `hub-gateway` 不作为主要对外入口；外部统一通过 `hub-web`
- 基础模式下 `hub-gateway` 不映射宿主机端口；开发模式下额外映射 `8081:8081` 仅用于联调与排障

### 9.3 健康检查

本设计要求新增 Gateway 无鉴权健康检查：

- `GET /healthz` 返回 `200`

原因：

- compose 需要可靠的长驻服务健康探针
- 当前仓库没有现成的 Hub 网关健康检查入口

实现要求：

- `/healthz` 挂在 `router` 根级，不经过 JWT 或 RBAC
- `/healthz` 只表示进程存活，不承担数据库/Redis readiness 语义
- 如需更细粒度探针，后续另增 `/readyz`，不纳入本次范围
- `hub-go-runtime` 的 compose `healthcheck.test` 使用镜像内自带的 `wget` 访问 `http://127.0.0.1:8081/healthz`

---

## 10. 开发模式设计

### 10.1 `docker-compose.dev.yml` 的职责

开发覆盖层只覆盖开发特有行为：

- 源码挂载
- Go 服务文件变更自动重启
- 前端 Vite dev server
- 依赖缓存卷

### 10.2 Web 开发模式

`hub-web` 在开发模式下切换为：

- 挂载 `hub/web` 源码
- 运行 `pnpm dev --host 0.0.0.0 --port 5173`
- 额外暴露 `hub-gateway` 的 `8081:8081`

说明：

- API 与 WS 继续通过 Vite proxy 指向 `hub-gateway`
- 用户访问入口保持为 `http://localhost:5173`

### 10.3 Go 开发模式

`hub-gateway`、`hub-data-worker`、`hub-backtest-worker` 在开发模式下：

- 挂载 `hub/` 源码
- 使用文件监听器包裹 `go run`
- 代码变更时自动重新编译并重启对应进程

推荐使用 `air`；如果实现阶段选择其他等价工具，需要保持三类 Go 进程的热更新行为一致。

这里不使用“裸 `go run` + 手工重启”，因为那不满足开发模式的热更新目标。

#### 10.3.1 worker 开发镜像的双工具链

基础模式下 `hub-worker-runtime` 基于 `freqtradeorg/freqtrade:stable`，不含 Go 工具链；但开发模式要求 worker 容器内运行 `air` + `go run`，必须具备 Go 工具链。因此 `docker-compose.dev.yml` 必须为两个 worker 服务 override 成独立的开发镜像。

要求：

- 新增 `/Users/wxl/GolandProjects/freqtrade/hub/deploy/docker/Dockerfile.worker.dev`
- 基础镜像二选一：
  - **方案 W-A**：以 `golang:1.x-bookworm` 为基础，`apt install` Python 环境并 `pip install` freqtrade
  - **方案 W-B**：以 `freqtradeorg/freqtrade:stable` 为基础，拷入官方 Go 工具链（`golang` tar 解压到 `/usr/local/go` 并写入 `PATH`）
- 本设计推荐 **方案 W-B**：freqtrade 官方镜像已锁定 Python 运行时与依赖，在其上叠加 Go 工具链比在 Go 镜像上重装 freqtrade 风险小、与基础模式镜像行为一致
- 开发模式 worker 容器必须同时满足：`go run` 可用、`freqtrade` CLI 可用、`air` 可监听 `hub/` 源码变化
- `hub-gateway` 的开发镜像不受此影响，仍只需 Go 工具链

### 10.4 依赖缓存

开发模式引入命名卷缓存：

- Go module / build cache
- pnpm store / node_modules

原因：

- 避免每次重建 dev 容器都重新下载依赖

---

## 11. 失败语义

### 11.1 Fail Fast 约束

以下情况必须直接失败，不允许静默降级：

- `HUB_DB_URL`、`HUB_REDIS_URL`、`HUB_S3_*`、`HUB_JWT_SECRET`、`HUB_MASTER_KEY` 缺失
- `hub-artifacts` bucket 创建失败
- 数据库迁移失败
- 默认管理员初始化失败
- 默认 bot 登录失败（POST `/api/v1/token/login` 非 2xx）
- `freqtrade` 配置文件或策略文件缺失

### 11.2 一次性任务重启策略

以下一次性任务应为有限重试或不重启：

- `minio-init`
- `hub-migrate`
- `hub-seed-user`
- `hub-seed-bot`

原因：

- 如果它们无限重启，会把“初始化逻辑错误”伪装成“系统仍在工作”

### 11.3 长驻服务失败处理

以下长驻服务可以按 compose 默认策略重启：

- `freqtrade`
- `hub-gateway`
- `hub-data-worker`
- `hub-backtest-worker`
- `hub-web`

前提是：

- 它们的前置初始化已经成功完成

---

## 12. 验收标准

### 12.1 基础模式验收

执行：

```bash
docker compose up --build
```

应满足：

- `docker compose ps` 中所有长驻服务为 `running`
- 一次性任务为 `exited (0)`
- MinIO 中存在 `hub-artifacts`
- Hub 数据库 schema 已迁移到最新版本
- 默认管理员可以登录
- 默认 bot 已存在于 Hub
- `hub-web` 可访问
- `/api/hub/v1/auth/login` 可经由 `hub-web` 反代访问
- `/api/hub/v1/ws` 可建立 WebSocket 连接
- `freqtrade` API 可通过已 seed 的凭据被 Hub 成功访问

### 12.2 开发模式验收

执行：

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build
```

应满足：

- 修改 `hub/web` 代码后，浏览器可见前端热更新
- 修改 `hub` Go 代码后，对应服务自动重启
- Vite proxy 与 Gateway 连通
- worker 在容器内仍能正常调用 `freqtrade` CLI

### 12.3 最低自动化校验

实现阶段至少补充：

- `docker compose config` 语法校验
- 基础模式 smoke test
- 开发模式 smoke test

---

## 13. 范围控制与后续演进

### 13.1 本次实现范围

本次只交付：

- 双 compose 文件（`docker-compose.yml` + `docker-compose.dev.yml`）与 `.env.example` / 根目录 `.gitignore` 更新
- 三个新增一次性命令入口：`cmd/migrate`、`cmd/seed-user`、`cmd/seed-bot`
- Freqtrade 最小开发配置资产（`user_data/config.json` + `ComposeSampleStrategy`，`dry_run=true` 硬编码）
- 基础模式静态 web 反代（`hub-web-runtime` + nginx 规则，限定 `/api/hub/v1/` 并显式拒绝 `/api/hub/internal/`）
- 开发模式源码挂载与热更新（含 worker 双工具链开发镜像，见 §10.3.1）
- 从 [hub/cmd/gateway/main.go](/Users/wxl/GolandProjects/freqtrade/hub/cmd/gateway/main.go:1) 移除内嵌 `postgres.Migrate(...)`，使 `hub-migrate` 成为迁移唯一入口（见 §6.4）
- 扩展 [hub/internal/bots/repository.go](/Users/wxl/GolandProjects/freqtrade/hub/internal/bots/repository.go:1) 与 [hub/internal/bots/service.go](/Users/wxl/GolandProjects/freqtrade/hub/internal/bots/service.go:1)：新增 `Repository.FindByName` / `Repository.RotateCredentials` / `Service.UpsertByName`（见 §7.4）
- 改造 [hub/internal/data/worker.go](/Users/wxl/GolandProjects/freqtrade/hub/internal/data/worker.go:1) 与 [hub/internal/backtests/worker.go](/Users/wxl/GolandProjects/freqtrade/hub/internal/backtests/worker.go:1) 的 CLI 参数构造与 strategy 物化路径（见 §5.2 “所需 hub Go 代码改动”）
- Gateway 新增无鉴权 `GET /healthz` 端点（见 §9.3）

### 13.2 明确不在本次实现范围内

- `validation-worker` 容器化
- 多 bot 模板化自动部署
- 生产 secrets 管理
- 生产 TLS / 证书终止
- Kubernetes 或 Swarm 迁移

### 13.3 后续可选扩展

- 如果后续补齐 `cmd/validation-worker`，可按现有 worker 模式直接接入 compose
- 如果后续需要更强的一键体验，可增加“重置开发数据”脚本，但不纳入当前设计

---

## 14. 推荐执行命令

基础模式：

```bash
docker compose up --build
```

开发模式：

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build
```

停止：

```bash
docker compose down
```

开发模式停止：

```bash
docker compose -f docker-compose.yml -f docker-compose.dev.yml down
```
