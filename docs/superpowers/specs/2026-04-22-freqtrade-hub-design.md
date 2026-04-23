# Freqtrade Hub：按官方能力与当前 2026.3 运行态收敛后的设计文档

> **版本**: v0.5  
> **日期**: 2026-04-22  
> **状态**: 设计评审中  
> **事实来源**: Freqtrade 官方 stable 文档 + 当前本地 `2026.3` 运行态校验  

---

## 目录

1. [范围与边界](#1-范围与边界)
2. [事实依据](#2-事实依据)
3. [设计目标](#3-设计目标)
4. [系统架构](#4-系统架构)
5. [核心模块设计](#5-核心模块设计)
6. [API 契约与能力分级](#6-api-契约与能力分级)
7. [数据模型与存储](#7-数据模型与存储)
8. [前端设计](#8-前端设计)
9. [安全设计](#9-安全设计)
10. [部署与运维](#10-部署与运维)
11. [里程碑](#11-里程碑)
12. [风险与缓解](#12-风险与缓解)
13. [附录](#13-附录)

---

## 1. 范围与边界

### 1.1 本文档解决的问题
本文档定义一个位于浏览器 UI 与 Freqtrade Bot 之间的轻量聚合层，用于：

- 聚合多 Bot 的状态、交易、收益与实时消息
- 在 **不改动 Freqtrade 本体** 的前提下提供统一中文控制台
- 提供基于官方能力的回测任务编排、结果浏览与发布流程
- 在启用 FreqAI 时提供可观测增强

### 1.2 本文档不做的事情

- 不重新实现信号生成、下单、止损、ROI、平仓逻辑
- 不把策略 Python 代码能力伪装成 JSON 配置能力
- 不假设所有官方文档端点在当前 `trade` 模式实例中都可直接使用
- 不依赖未在官方稳定文档中承诺的私有文件格式作为唯一契约

### 1.3 当前本地已验证运行态
以下信息来自当前工作区本地实例校验：

| 项目 | 当前值 |
|------|------|
| Freqtrade 版本 | `2026.3` |
| API 版本 | `2.47` |
| 运行模式 | `dry_run` |
| 交易模式 | `spot` |
| 启动命令 | `trade --config /freqtrade/user_data/config.json --strategy SampleStrategy` |
| Web 模式 | **未启用** `freqtrade webserver` |
| FreqAI | **未启用** |
| OpenAPI `/docs` | `enable_openapi=false` |
| 强制入场 | `force_entry_enable=false` |
| 当前交易状态 | 已存在 1 笔 open trade |

### 1.4 本设计的约束写法
文中能力分三类：

- **已验证**：已在当前本地 `2026.3` 运行态通过接口或日志验证
- **官方条件能力**：官方 stable 文档明确存在，但依赖特定运行模式、配置或额外组件
- **不纳入设计承诺**：官方未稳定承诺，或当前版本/运行态已证伪

---

## 2. 事实依据

### 2.1 官方文档

- [REST API](https://www.freqtrade.io/en/stable/rest-api/)
- [Message WebSocket](https://www.freqtrade.io/en/stable/rest-api/#message-websocket)
- [Configuration](https://www.freqtrade.io/en/stable/configuration/)
- [Strategy Customization](https://www.freqtrade.io/en/stable/strategy-customization/)
- [Backtesting](https://www.freqtrade.io/en/stable/backtesting/)
- [Utility Subcommands](https://docs.freqtrade.io/en/stable/utils/)
- [freqUI](https://www.freqtrade.io/en/latest/freq-ui/)
- [FreqAI Configuration](https://www.freqtrade.io/en/stable/freqai-configuration/)
- [FreqAI Parameter Table](https://www.freqtrade.io/en/stable/freqai-parameter-table/)
- [Configuration JSON Schema](https://schema.freqtrade.io/schema.json)

### 2.2 当前本地已验证接口
以下接口已在当前实例上直接验证可用：

- `GET /api/v1/ping`
- `POST /api/v1/token/login`
- `GET /api/v1/version`
- `GET /api/v1/show_config`
- `GET /api/v1/health`
- `GET /api/v1/status`
- `GET /api/v1/count`
- `GET /api/v1/locks`
- `GET /api/v1/profit`
- `GET /api/v1/pair_candles`
- `GET /api/v1/message/ws?token=...`

### 2.3 当前本地已验证为不可直接依赖的接口
以下接口在当前 `trade` 模式实例上不能作为 Hub 基础能力假设：

- `GET /api/v1/commands`：当前返回 `404 Not Found`
- `GET /api/v1/strategies`：当前返回 `Bot is not in the correct state.`
- `GET /api/v1/available_pairs`：当前返回 `Bot is not in the correct state.`
- `GET /api/v1/pair_history`：当前返回 `Bot is not in the correct state.`

### 2.4 关键事实结论

1. Freqtrade 当前可稳定作为 **交易执行与风控引擎** 使用，Hub 不应重复实现这部分。
2. `informative_pairs` 属于策略代码能力，不是 `config.json` 中的 schema 字段。
3. 回测是官方能力，但不能建模为“当前 trade bot 上一定有统一稳定 REST 端点”。
4. FreqAI 的 `%*` 特征默认不会保留在返回数据中；要用于绘图与监控应使用 `%%*`。
5. 强制入场是条件能力，当前本地配置未启用。

---

## 3. 设计目标

### 3.1 总体目标
构建 **Freqtrade Hub**，作为面向多个 Freqtrade 实例的统一聚合与运维控制台。

### 3.2 核心目标

- 多 Bot 统一登录、统一监控、统一操作
- 将当前已验证的交易运行能力稳定暴露为中文控制台
- 将回测能力收敛为 **独立任务体系**，不耦合当前 `trade` 模式实例
- 在启用 FreqAI 的 Bot 上提供可观测增强，但不把 FreqAI 设为前提

### 3.3 真实闭环定义
本项目承诺的闭环是：

1. 选择策略类与配置文件
2. 编辑 **官方 schema 支持** 且适合配置层管理的运行参数
3. 发起回测任务
4. 查看回测结果与标签统计
5. 将同一策略/配置发布到 `dry_run` Bot
6. 通过 REST + WebSocket 观察运行结果
7. 复制为独立 live 配置并切换到实盘 Bot

### 3.4 明确不承诺的闭环
以下闭环不在本文档承诺范围内：

- 纯 UI 拖拽生成完整策略 Python 逻辑
- 通过 `reload_config` 无条件热更新所有策略行为
- 在当前单个 `trade` 模式 Bot 上直接完成“策略发现 + 回测 + 交易”一体化

---

## 4. 系统架构

### 4.1 角色划分

```text
┌──────────────────────────────────────────────┐
│              Browser UI (React)              │
└────────────────┬─────────────────────────────┘
                 │ REST + WebSocket
┌────────────────▼─────────────────────────────┐
│           Freqtrade Hub Gateway              │
│  Auth / Bot Registry / REST Adapter / WS Hub │
│  Config Store / Backtest Orchestrator        │
└───────┬──────────────────────┬───────────────┘
        │                      │
        │                      │
┌───────▼────────┐    ┌────────▼────────────────┐
│ Trade Bot(s)   │    │ Backtest Worker(s)      │
│ freqtrade trade│    │ freqtrade backtesting   │
│ dry/live        │    │ or freqtrade webserver  │
└────────────────┘    └─────────────────────────┘
```

### 4.2 架构原则

- 交易 Bot 与回测 Worker 分离
- Hub 只聚合与编排，不代替 Freqtrade 本体
- 当前本地运行态以 `trade` Bot 为基线
- 回测相关能力通过 **独立 Worker** 落地，不依赖当前 `trade` Bot 提供
- 控制面元数据以 **Postgres** 为唯一真相源；SQLite 仅用于单机开发
- 多副本 lease、共享缓存与事件分发以 **Redis** 为基础设施
- 策略代码包、配置快照与回测产物以 **S3 兼容对象存储** 为统一持久化介质

### 4.2.1 中后端技术栈约束

- Gateway 的 HTTP 框架统一使用 `Gin`（`github.com/gin-gonic/gin`），负责路由、中间件编排与 JSON 绑定
- 控制面数据库访问统一使用 `GORM`（`gorm.io/gorm` + `gorm.io/driver/postgres`），面向 Postgres 承担模型映射、查询与事务
- 数据库 DDL 仍以 SQL migration 为唯一来源；`GORM AutoMigrate` 不纳入设计承诺，避免运行态 schema 漂移

### 4.3 当前本地可落地的最小拓扑

```text
Browser UI
   │
   ▼
Hub Gateway
   │
   └── 1 x freqtrade trade (dry_run, SampleStrategy, spot)
```

### 4.4 目标拓扑

```text
Browser UI
   │
   ▼
Hub Gateway
   ├── N x trade bot (dry_run/live)
   └── M x backtest worker

Postgres  ← metadata / tasks / idempotency / audit
Redis     ← lease / event bus / distributed cache
Object Storage (S3/MinIO) ← strategy bundles / config snapshots / backtest artifacts
```

### 4.5 两条核心时序

#### 4.5.1 当前已成立：运行监控链路

```text
UI            Hub               Trade Bot
 │  登录        │                   │
 │────────────▶│                   │
 │             │ POST /token/login │
 │             │──────────────────▶│
 │             │◀──── JWT ─────────│
 │ GET status  │                   │
 │────────────▶│ GET /status       │
 │             │──────────────────▶│
 │             │◀──── trade ───────│
 │◀────────────│                   │
 │ subscribe   │                   │
 │────────────▶│ WS /message/ws    │
 │             │──────────────────▶│
 │             │◀── entry/exit/... │
 │◀────────────│                   │
```

#### 4.5.2 设计承诺：回测与发布链路

```text
UI              Hub                  Backtest Worker
 │ 提交任务        │                         │
 │───────────────▶│ 入队 queued              │
 │                │◀──── claim task ────────│
 │                │──── command spec ──────▶│
 │                │◀── heartbeat / event ───│
 │                │◀── artifact manifest ───│
 │◀── 进度/结果 ──│                         │
 │ 选择结果发布    │                         │
 │───────────────▶│ 生成 dry/live 配置快照   │
 │                │ 交由目标 Bot 使用        │
```

### 4.6 分布式控制面

#### 4.6.1 上游 Bot 连接单主原则
为避免多副本 Gateway 对同一个 Bot 建立重复上游连接，采用 **每 Bot 单主 owner** 模式：

- Redis key：`hub:bot-owner:{bot_id}`
- 获取方式：`SET NX EX`
- owner 续租周期：10s
- lease TTL：30s
- 只有 owner 节点维护该 Bot 的上游 WebSocket 与轮询型健康检查
- owner 节点把标准化事件写入 Redis Stream `hub:bot-events:{bot_id}`
- 任意 Gateway 副本都可以消费 Stream，并扇出给本机下游客户端

#### 4.6.2 缓存一致性模型

- **L1**：Gateway 进程内 LRU，只做短 TTL 加速
- **L2**：Redis，作为多副本共享缓存
- 写操作成功后发布失效事件到 `hub:cache-invalidate`
- L1 缓存项带 `version`
- 收到更高版本失效事件后立即淘汰本地缓存

#### 4.6.3 WebSocket 状态一致性
前端展示的 Bot 状态以 Hub 共享运行态为准，而不是以当前接入的 Gateway 副本本地连接状态为准。

状态拆分：

- **bot upstream state**：由 owner 节点维护并写入 Redis / Postgres
- **client downstream state**：仅对当前 Gateway 副本本地有效

#### 4.6.4 事件顺序与去重

- 每个 Bot 事件携带 `event_id` 与 `event_seq`
- `event_seq` 由 owner 节点按 `bot_id` 单调递增生成
- 下游消费端按 `bot_id + event_seq` 去重
- Gateway 本地重连时可从最近消费的 Stream offset 继续补齐短窗口事件

---

## 5. 核心模块设计

### 5.1 聚合网关

#### 5.1.1 职责

- 维护多个 Bot 的连接与认证
- 代理已验证或明确条件化的官方接口
- 汇总状态、收益、开放交易与实时事件
- 编排回测任务，不把回测 REST 直接透传给交易 Bot

#### 5.1.2 运行时注册信息

```go
type BotMeta struct {
    ID            string
    Name          string
    BaseURL       string
    WSBaseURL     string
    CredentialID  string
    ConfigRef     string
    StrategyRef   string
    Mode          string // trade_dry, trade_live, backtest_worker
    State         string // online, degraded, offline
    Version       string
    APIVersion    string
    LastPingAt    time.Time
    UpstreamOwner string
    LeaseUntil    time.Time
    ForceEntryOn  bool
    FreqAIEnabled bool
}

type BotSecrets struct {
    Username string
    Password string
    WSToken  string
}

type BotSession struct {
    AccessToken  string
    RefreshToken string
    ExpiresAt    time.Time
    RefreshedAt  time.Time
}
```

说明：

- `BotMeta` 只保存运行态元数据与引用字段
- 加密凭据统一存放在 `bot_credentials` 中，由 `CredentialID` 关联
- `StrategyRef` 指向不可变策略包，`ConfigRef` 指向不可变配置快照
- `BotSession` 只存在于进程内内存，不落库

#### 5.1.3 认证

- Hub 到 Bot 使用官方 Basic 登录换 JWT
- Hub 到 Bot WebSocket 使用 `ws_token`
- JWT `access_token` / `refresh_token` 仅存于进程内 `BotSession`
- 当前版本不依赖 `/commands` 作为认证后能力探测基座

#### 5.1.4 健康检查
基础健康检查只使用当前已验证稳定的端点：

- `GET /api/v1/ping`
- `GET /api/v1/version`
- `GET /api/v1/health`
- `GET /api/v1/show_config`

#### 5.1.5 缓存

| 数据 | TTL | 说明 |
|------|-----|------|
| `/version` | 1h | 版本变化低频 |
| `/show_config` | 5m | 作为能力判断依据 |
| `/status` | 2s | 开放交易列表 |
| `/count` | 2s | 交易槽占用 |
| `/profit` | 10s | 收益概览 |
| `/locks` | 5s | 风控锁 |
| `/pair_candles` | 1s | 运行时 K 线 |

#### 5.1.6 多副本一致性

- Redis 为共享缓存与事件总线
- 本地 LRU 只做加速，不作为一致性依据
- 所有写操作必须按 `Postgres -> Redis -> invalidate event` 顺序提交
- 上游 owner 切换后，新 owner 必须先刷新 `/show_config`、`/health`、`/version` 再宣布 `online`

### 5.2 多 Bot 管理

#### 5.2.1 支持的 Bot 类型

- `trade_dry`
- `trade_live`
- `backtest_worker`

#### 5.2.2 当前 2026.3 基线能力
当前本地仅验证 `trade_dry` 类型，因此 Hub 第一阶段必须先围绕该类型完成。

#### 5.2.3 Bot 操作
对 `trade` Bot 暴露以下操作：

- 查询状态
- 查询开放交易与收益
- 查询锁
- 查询黑白名单（按官方接口条件启用）
- 启停与暂停
- 条件化强制入场/强制出场

### 5.3 运行参数编辑器

#### 5.3.1 定位
这是 **运行参数编辑器**，不是策略代码编辑器。

#### 5.3.2 允许管理的内容
仅允许管理官方 schema 与配置文档中明确存在、且适合配置层下发的字段，例如：

- `timeframe`
- `minimal_roi`
- `stoploss`
- `use_exit_signal`
- `exit_profit_only`
- `ignore_roi_if_entry_signal`
- `unfilledtimeout`
- `max_open_trades`
- `order_types`
- `order_time_in_force`
- `pairlists`
- `exchange.pair_whitelist`
- `exchange.pair_blacklist`

#### 5.3.3 明确不支持的内容

- `informative_pairs` 代码逻辑
- `populate_*`、`custom_stoploss`、`custom_exit` 等策略 Python 实现
- FreqAI `feature_engineering_*()` 与 `set_freqai_targets()` 代码

#### 5.3.4 下发流程

1. Hub 读取配置文件快照
2. Hub 对变更做 JSON Schema 校验
3. Hub 写入新的配置快照
4. Hub 调用 `POST /api/v1/reload_config`
5. Hub 重新读取 `GET /api/v1/show_config` 确认生效结果

说明：是否完全生效由 Freqtrade 自身 reload 语义决定，Hub 不做隐式兜底。

#### 5.3.5 最终运行态判定
官方配置优先级不是“只看配置文件”，而是：

- CLI 参数
- 环境变量
- 配置文件（可多文件合并，后者覆盖前者）
- 策略默认值

因此 Hub 保存的 `config_ref` 只是**期望配置**，最终生效配置必须以启动参数与运行态回读结果为准。

Hub 约束：

- 每次 `start` / `reload-config` / `publish` 都生成不可变 `launch_manifest`
- 操作完成后必须回读 `GET /api/v1/show_config`
- 对 Hub 管理字段做 `desired vs effective` 对比
- 若出现不一致，标记 `CONFIG_DRIFT_DETECTED`，并把 Bot 状态降为 `degraded`

#### 5.3.6 Launch Manifest
每次运行都生成不可变发布清单，至少包含：

- `strategy_class`
- `strategy_ref`
- `config_ref`
- `config_files[]`
- `cli_args[]`
- `env_overrides_ref`
- `data_snapshot_id`
- `image_digest`
- `target_freqtrade_version`

说明：

- `launch_manifest` 是 Hub 判断“当前实例究竟按什么启动”的唯一依据
- `show_config` 是 Hub 判断“当前实例最终按什么生效”的唯一依据
- 二者组合后，才能关闭配置漂移问题

### 5.4 回测复盘

#### 5.4.1 设计前提

- 官方支持 `freqtrade backtesting`
- 官方支持 `freqtrade webserver` + FreqUI 回测
- 当前本地实例未启用 `webserver`

因此本设计的默认实现选择为：

- **主路径**：独立 CLI Backtest Worker
- **可选路径**：独立 Webserver Worker

#### 5.4.2 历史数据平面
官方的 `backtesting`、`lookahead-analysis`、`recursive-analysis` 都依赖**已准备好的历史数据**。因此 Hub 必须把“数据是否就绪”建模为一等公民，而不是隐含前提。

Hub 引入 `data_snapshot` 概念，至少冻结以下维度：

- `exchange`
- `trading_mode`
- `candle_types`
- `timeframes`
- `timerange`
- `pairlist_snapshot_id`
- `datadir_ref`
- `startup_buffer_candles`

设计约束：

- Worker 在 `data_snapshot.status != ready` 时不得开始回测
- 历史数据准备可由专用 `data_worker` 执行，也可由 Backtest Worker 的 `preparing` 阶段执行
- `freqtrade download-data` 是**策略无关**命令，不会自动考虑策略的 `startup_candle_count`
- 因此 Hub 必须根据策略声明的 `startup_candle_count` 额外计算回测前的下载缓冲区
- Futures 模式下，必须把 `mark`、`funding_rate` 等必要 candle types 作为数据快照的一部分，而不是运行时隐式推导

#### 5.4.3 可复现性契约
不是所有回测都可直接视为“可发布结果”。Hub 将回测区分为两类：

- `exploratory`：探索性回测，允许更快但不完全可复现
- `publishable`：可发布回测，必须满足严格可复现条件

`publishable` 回测约束：

- 固定 `strategy_ref`
- 固定 `config_ref`
- 固定 `data_snapshot_id`
- 固定 `pairlist_snapshot_id`
- 固定 `image_digest` / `target_freqtrade_version`
- 强制 `--cache none`
- 不允许直接依赖动态 pairlist 结果
- 如需动态 pairlist，必须先通过 `test-pairlist` 或等价流程固化成静态 pairlist 快照

补充说明：

- 官方回测默认会复用最近缓存，因此不显式关闭缓存会破坏“同一次发布评审对应同一份结果”的确定性
- 官方回测 zip 仅包含策略文件、参数文件和脱敏配置，不包含额外依赖，因此 Hub 还必须额外保存依赖清单 / 镜像摘要
- `--timeframe-detail`、`--enable-protections`、`--fee`、`--dry-run-wallet`、`--max-open-trades` 等会影响结果解释的参数，都必须进入 `launch_manifest`

#### 5.4.4 任务调度模型
采用 **Hub 调度、Worker 主动 claim、Worker 回调进度** 的闭环模型。

任务状态机：

```text
queued
  -> claimed
  -> preparing
  -> running
  -> exporting
  -> analyzing
  -> uploading
  -> completed | failed | canceled
```

调度规则：

- Hub 将任务写入 `backtest_tasks`
- Worker 通过 claim 接口领取任务
- 领取成功后获得 `lease_id`
- Worker 必须周期性 heartbeat 续租
- lease 过期后，任务回到 `queued` 或进入 `failed`
- 同一时刻一个任务只允许一个有效 lease

#### 5.4.5 CLI Worker 与 Hub 通信协议
CLI Worker 不依赖解析共享目录中的外部状态，而通过 Hub 内部协议上报进度与终态。

内部接口：

1. `POST /api/hub/internal/v1/worker-tasks/claim`
2. `POST /api/hub/internal/v1/worker-tasks/{taskId}/heartbeat`
3. `POST /api/hub/internal/v1/worker-tasks/{taskId}/events`
4. `POST /api/hub/internal/v1/worker-tasks/{taskId}/complete`
5. `POST /api/hub/internal/v1/worker-tasks/{taskId}/fail`

`claim` 返回示例：

```json
{
  "task_id": "bt_01",
  "lease_id": "lease_abc",
  "command": [
    "freqtrade",
    "backtesting",
    "--config", "/workspace/config.json",
    "--strategy", "MyStrategy",
    "--export", "signals",
    "--backtest-directory", "/workspace/out"
  ],
  "strategy_bundle_ref": "s3://hub-artifacts/strategies/sha256:...",
  "config_ref": "s3://hub-artifacts/configs/sha256:...",
  "result_upload_prefix": "s3://hub-artifacts/backtests/bt_01/"
}
```

`events` 请求示例：

```json
{
  "lease_id": "lease_abc",
  "event_seq": 7,
  "phase": "running",
  "progress_pct": 60,
  "message": "backtesting main phase",
  "metrics": {
    "stdout_offset": 12492,
    "cpu_pct": 310,
    "rss_mb": 1820
  }
}
```

#### 5.4.6 进度语义
`freqtrade backtesting` 没有稳定文档化的结构化进度 API，因此 Hub 只承诺 **阶段型进度**，不承诺精确到 candle 数量的百分比。

默认阶段映射：

| phase | progress_pct |
|------|------|
| `preparing` | 5 |
| `running` | 60 |
| `exporting` | 80 |
| `analyzing` | 90 |
| `uploading` | 95 |
| `completed` | 100 |

说明：

- `progress_pct` 用于 UI 反馈，不作为业务判断依据
- 真实成功与否只由 `complete` / `fail` 终态决定

#### 5.4.7 产物存储与同步方案
每个回测任务使用独立输出目录，避免依赖 `.last_result.json` 这样的弱契约文件。

示例：

```text
user_data/backtest_results/tasks/<task-id>/
  ├── report.zip
  ├── report.meta.json
  ├── signals.pkl        # 仅当 export=signals
  └── analysis/
```

分布式部署下的正式方案：

- **主方案**：S3 兼容对象存储（AWS S3 / MinIO）
- **单机 fallback**：共享卷 / 本地目录

存储规则：

- 策略包：`strategies/{sha256}/bundle.tar.gz`
- 配置快照：`configs/{sha256}.json`
- Pairlist 快照：`pairlists/{sha256}.json`
- Launch Manifest：`launch-manifests/{id}.json`
- 数据快照清单：`data-snapshots/{id}/manifest.json`
- 回测产物：`backtests/{task_id}/...`
- 审计快照：`audit/{yyyy}/{mm}/{id}.json`

#### 5.4.8 策略代码与参数包
为解决分布式部署中的策略同步问题，Hub 引入 **不可变策略包**：

- 内容：策略 Python 文件、可选参数文件、依赖元数据、摘要文件、兼容性元数据
- 标识：`sha256` 摘要
- 发布：Worker 和 Bot 启动前按 `StrategyRef` 拉取到本地临时目录
- 原则：运行时只消费不可变包，不直接依赖共享可写策略目录

兼容性元数据至少包含：

- `strategy_class`
- `INTERFACE_VERSION`
- 策略自定义 `version()` 返回值（如果实现）
- `target_freqtrade_version`
- `image_digest`

说明：Freqtrade 不负责为用户保存历史策略版本，因此 Hub 必须自行保留这些回滚与兼容性字段。

#### 5.4.9 结果展示

- 回测报告摘要
- 逐笔交易列表
- `enter_tag` 统计
- `exit_reason` 统计
- `mix_tags` 统计
- 多次回测横向对比

#### 5.4.10 质量验证
Hub 把下列两个官方命令视为“可发布结果”的前置质量闸门：

- `freqtrade lookahead-analysis`
- `freqtrade recursive-analysis`

质量闸门语义：

- `lookahead-analysis` 结果为 `has_bias = Yes` 时，任务不可发布
- `lookahead-analysis` 只验证实际触发过的信号；若覆盖不足，则状态记为 `unverified`
- `recursive-analysis` 不要求所有指标绝对零偏差，而要求偏差低于项目阈值，或经人工审核接受
- 只要存在 `failed` 或 `unverified` 的 gate，任务就不能直接进入 live 发布

#### 5.4.11 详细分析
当用户需要更细粒度复盘或质量追溯时，Hub 调用：

- `freqtrade backtesting --export signals`
- `freqtrade backtesting-analysis`
- `freqtrade lookahead-analysis`
- `freqtrade recursive-analysis`

#### 5.4.12 与当前运行态的关系
回测能力属于本文档的正式设计范围，但不是当前本地 `trade` 实例已经具备的能力；需要额外部署 `backtest_worker`。

### 5.5 FreqAI 实验室

#### 5.5.1 启用条件

- Bot 配置中 `freqai.enabled=true`
- 目标策略实际调用 `self.freqai.start(...)`
- 需要展示特征绘图时，策略显式使用 `%%*`

#### 5.5.2 当前本地状态
当前本地实例未启用 FreqAI，因此本模块为 **官方条件能力**，不是当前已验证功能。

#### 5.5.3 可观测范围

- 训练频率：`freqai.live_retrain_hours`
- 预测列：`&*`
- 置信辅助列：`do_predict`、`DI_values`
- 特征重要性：仅当 `plot_feature_importances > 0` 且模型产物可访问

#### 5.5.4 不再错误承诺的内容

- 不默认展示 `%*` 特征列
- 不把“特征重要性文件一定可读”作为前提
- 不把日志正则解析写成唯一真相来源，配置与可见数据需交叉验证

### 5.6 自选行情与交易总览

#### 5.6.1 数据来源

- `GET/POST /api/v1/pair_candles`
- Message WebSocket `new_candle`
- Message WebSocket `entry` / `exit` / `entry_fill` / `exit_fill`

#### 5.6.2 当前已成立能力
这部分是当前本地实例上最接近完整可落地的 Hub 能力：

- K 线查看
- 开放交易查看
- 收益概览
- 锁查看
- 实时交易消息

### 5.7 发布到 dry-run / live

#### 5.7.1 Dry-run 发布

1. 选择已完成的 `publishable` 回测任务
2. 校验 `lookahead-analysis` 与 `recursive-analysis` 质量闸门
3. 生成目标 `launch_manifest`
4. 生成 dry-run 配置快照并绑定独立 DB
5. 启动或重载 dry-run Bot
6. 回读 `show_config`，校验 `desired vs effective`
7. 通过 Hub 观察实际交易行为

#### 5.7.2 Live 发布
Live 发布必须显式满足：

- 已通过 dry-run 发布与观察窗口
- 质量闸门状态全部为 `passed` 或经审批的 `manual_override`
- `dry_run=false`
- 独立数据库
- 已配置交易所 API Key/Secret
- 与 dry-run 分离的 bot_name / 端口 / 日志
- 已冻结 `launch_manifest`

#### 5.7.3 发布质量闸门
进入发布流程前，Hub 至少检查：

- `data_snapshot.status = ready`
- 回测为 `publishable`
- 使用静态 `pairlist_snapshot`
- 使用 `--cache none`
- `lookahead-analysis` 未发现偏差
- `recursive-analysis` 达到项目阈值
- `show_config` 回读结果与 `launch_manifest` 不冲突

任何一项失败时：

- 结果可保留为研究记录
- 不得直接进入 live 发布
- UI 必须显式标记为 `not_publishable`

#### 5.7.4 闭环责任划分

- 信号产生：策略 + Freqtrade
- 下单与平仓：Freqtrade
- 风控锁与 ROI/Stoploss：Freqtrade
- 观测、回测编排、发布编排：Hub

---

## 6. API 契约与能力分级

### 6.1 上游接口分级

| 分类 | 端点 | 分级 | 说明 |
|------|------|------|------|
| Auth | `POST /api/v1/token/login` | 已验证 | 当前可用 |
| Auth | `POST /api/v1/token/refresh` | 官方条件能力 | 文档存在，当前未单独验证 |
| Health | `GET /api/v1/ping` | 已验证 | 当前可用 |
| Meta | `GET /api/v1/version` | 已验证 | 当前可用 |
| Config | `GET /api/v1/show_config` | 已验证 | 当前可用 |
| System | `GET /api/v1/health` | 已验证 | 当前可用 |
| Trade | `GET /api/v1/status` | 已验证 | 当前可用 |
| Trade | `GET /api/v1/count` | 已验证 | 当前可用 |
| Lock | `GET /api/v1/locks` | 已验证 | 当前可用 |
| Stats | `GET /api/v1/profit` | 已验证 | 当前可用 |
| Data | `GET/POST /api/v1/pair_candles` | 已验证 | 当前可用 |
| WS | `/api/v1/message/ws?token=` | 已验证 | 当前可用 |
| State | `/start` `/stop` `/pause` `/stopbuy` | 官方条件能力 | 文档存在，当前未逐项验证 |
| Config | `POST /api/v1/reload_config` | 官方条件能力 | 文档存在，当前未逐项验证 |
| Trade | `POST /api/v1/forceenter` | 官方条件能力 | 依赖 `force_entry_enable=true` |
| Trade | `POST /api/v1/forceexit` | 官方条件能力 | 文档存在，当前未逐项验证 |
| Meta | `GET /api/v1/commands` | 不纳入设计承诺 | 当前 2026.3 返回 404 |
| Data | `GET /api/v1/strategies` | 官方条件能力 | 当前 `trade` 模式不可用 |
| Data | `GET /api/v1/strategy/{name}` | 官方条件能力 | 当前未验证 |
| Data | `GET /api/v1/available_pairs` | 官方条件能力 | 当前 `trade` 模式不可用 |
| Data | `GET /api/v1/pair_history` | 官方条件能力 | 当前 `trade` 模式不可用 |

#### 6.1.1 稳定性附注

- 官方文档把 `pair_candles`、`pair_history`、`plot_config`、`strategies`、`available_pairs` 标为 **Alpha**
- Alpha 接口只能作为 UI 增强数据源，不能作为审计、发布或风控判断的唯一真相源
- JWT `access_token` 有短时效，Hub 必须主动刷新 `refresh_token`，不能等到前端请求失败后再补救
- 官方推荐优先使用 `freqtrade-client`，Hub 自研调用逻辑需按此兼容上游认证与参数语义
- `freqtrade webserver` 官方仍标注为 experimental，因此 Webserver Worker 不能作为唯一生产闭环前提

### 6.2 WebSocket

- 端点：`/api/v1/message/ws?token=<ws_token>`
- 订阅格式：`{"type":"subscribe","data":[...]}`
- 当前设计使用的消息类型：
  - `whitelist`
  - `analyzed_df`
  - `new_candle`
  - `entry`
  - `exit`
  - `entry_fill`
  - `exit_fill`
  - `entry_cancel`
  - `exit_cancel`

### 6.3 Hub 对前端 REST

#### 认证

```http
POST /api/hub/v1/auth/login
POST /api/hub/v1/auth/refresh
```

#### Bot 管理

```http
GET    /api/hub/v1/bots
POST   /api/hub/v1/bots
GET    /api/hub/v1/bots/{id}
PATCH  /api/hub/v1/bots/{id}
DELETE /api/hub/v1/bots/{id}
POST   /api/hub/v1/bots/{id}/actions/start
POST   /api/hub/v1/bots/{id}/actions/stop
POST   /api/hub/v1/bots/{id}/actions/pause
POST   /api/hub/v1/bots/{id}/actions/reload-config
```

#### 运行监控

```http
GET /api/hub/v1/bots/{id}/status
GET /api/hub/v1/bots/{id}/count
GET /api/hub/v1/bots/{id}/profit
GET /api/hub/v1/bots/{id}/locks
GET /api/hub/v1/bots/{id}/candles?pair=PRESPAX/USDT&timeframe=5m&limit=200
GET /api/hub/v1/aggregate/open-trades
GET /api/hub/v1/aggregate/profit
```

#### 运行参数

```http
GET  /api/hub/v1/bots/{id}/config
PUT  /api/hub/v1/bots/{id}/config/runtime
POST /api/hub/v1/bots/{id}/config/reload
```

关键写操作要求请求头：

```http
Idempotency-Key: <uuid>
```

#### 回测

```http
POST /api/hub/v1/backtests
GET  /api/hub/v1/backtests
GET  /api/hub/v1/backtests/{taskId}
GET  /api/hub/v1/backtests/{taskId}/validations
POST /api/hub/v1/backtests/{taskId}/validations/lookahead
POST /api/hub/v1/backtests/{taskId}/validations/recursive
POST /api/hub/v1/backtests/{taskId}/publish/dry-run
POST /api/hub/v1/backtests/{taskId}/publish/live
```

关键写操作要求请求头：

```http
Idempotency-Key: <uuid>
```

#### 数据与清单

```http
POST /api/hub/v1/data-snapshots
GET  /api/hub/v1/data-snapshots
GET  /api/hub/v1/data-snapshots/{id}
POST /api/hub/v1/pairlists/resolve
GET  /api/hub/v1/pairlists/{id}
GET  /api/hub/v1/launch-manifests/{id}
```

#### FreqAI

```http
GET /api/hub/v1/bots/{id}/freqai/summary
GET /api/hub/v1/bots/{id}/freqai/predictions
GET /api/hub/v1/bots/{id}/freqai/training
GET /api/hub/v1/bots/{id}/freqai/features
```

说明：当目标 Bot 未启用 FreqAI 时，返回显式 `FEATURE_NOT_ENABLED`。

### 6.4 Hub 对前端 WebSocket

- 端点：`/api/hub/v1/ws?token=<hub_access_token>`

消息示例：

```json
{
  "type": "entry_fill",
  "bot_id": "dryrun-a",
  "data": {
    "pair": "PRESPAX/USDT",
    "trade_id": 1
  },
  "ts": "2026-04-22T03:58:21Z"
}
```

Hub 扩展消息：

- `bot_state`
- `backtest_progress`
- `backtest_finished`
- `training_status`
- `gateway_alert`

### 6.5 错误码

```json
{
  "error": {
    "code": "FEATURE_NOT_ENABLED",
    "message": "FreqAI is not enabled for this bot."
  }
}
```

推荐错误码：

- `BOT_NOT_FOUND`
- `BOT_OFFLINE`
- `BOT_AUTH_EXPIRED`
- `UPSTREAM_ERROR`
- `VALIDATION_ERROR`
- `FEATURE_NOT_ENABLED`
- `FEATURE_NOT_AVAILABLE_IN_MODE`
- `RATE_LIMITED`
- `IDEMPOTENCY_KEY_REQUIRED`
- `IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_PAYLOAD`
- `TASK_LEASE_EXPIRED`
- `DATA_SNAPSHOT_NOT_READY`
- `BACKTEST_NOT_PUBLISHABLE`
- `QUALITY_GATE_FAILED`
- `CONFIG_DRIFT_DETECTED`
- `ALPHA_ENDPOINT_UNAVAILABLE`
- `UNVERIFIED_SIGNAL_COVERAGE`

### 6.6 Hub 内部 Worker API

#### Worker 认证

- Worker 通过独立 `worker_token` 调用 Hub 内部接口
- `worker_token` 不复用 Bot 凭据
- 每个 Worker 有独立 `worker_id`

#### 内部接口

```http
POST /api/hub/internal/v1/worker-tasks/claim
POST /api/hub/internal/v1/worker-tasks/{taskId}/heartbeat
POST /api/hub/internal/v1/worker-tasks/{taskId}/events
POST /api/hub/internal/v1/worker-tasks/{taskId}/complete
POST /api/hub/internal/v1/worker-tasks/{taskId}/fail
```

这些接口只供 Worker 使用，不暴露给前端。

补充约定：

- 同一套 `claim / heartbeat / events / complete / fail` 协议可复用于 `backtest`、`data_sync`、`validation` 三类任务
- `claim` 响应中必须包含 `task_type`
- `data_worker` 与 `backtest_worker` 可以是不同进程角色，但 lease 语义保持一致

#### Worker 回调幂等

- `heartbeat` 以 `task_id + lease_id + tick` 幂等
- `events` 以 `task_id + event_seq` 幂等
- `complete` / `fail` 以 `task_id + lease_id` 幂等

---

## 7. 数据模型与存储

### 7.1 存储选型

| 数据 | 存储 |
|------|------|
| Hub 用户、任务、审计、幂等元数据 | Postgres（SQLite 仅单机开发） |
| 分布式 lease / 共享缓存 / 事件总线 | Redis |
| 策略包 / 配置快照 / pairlist 快照 / launch manifest / 回测产物 | S3 兼容对象存储（单机可退化到共享卷） |
| 历史 OHLCV / futures candle 数据 | 共享卷或对象存储同步后 staged 到 worker `datadir` |
| 本地短期热数据缓存 | 进程内 LRU |
| Worker 临时工作目录 | 节点本地磁盘 |

### 7.2 关键表

```text
users(id, username, password_hash, role, created_at)
bots(
  id, name, mode, base_url, ws_base_url, credential_id,
  running_launch_ref, state, api_version, version,
  force_entry_on, freqai_enabled, created_at, updated_at
)
bot_credentials(
  id, username_enc, password_enc, ws_token_enc,
  dek_wrapped, nonce, key_version, created_at, updated_at
)
strategy_revisions(
  id, strategy_ref, strategy_class, interface_version, strategy_version,
  target_freqtrade_version, image_digest, dependency_ref, created_at
)
pairlist_snapshots(id, source_type, pairlist_ref, created_at)
data_snapshots(
  id, exchange, trading_mode, candle_types_json, timeframes_json,
  pairlist_snapshot_id, timerange, datadir_ref,
  startup_buffer_candles, status, created_at, updated_at
)
launch_manifests(
  id, strategy_revision_id, config_ref, data_snapshot_id, pairlist_snapshot_id,
  config_files_json, cli_args_json, env_overrides_ref,
  image_digest, target_freqtrade_version, created_at
)
workers(id, worker_type, status, capabilities_json, last_heartbeat_at, created_at)
backtest_tasks(
  id, launch_manifest_id, strategy_revision_id, config_ref, data_snapshot_id,
  reproducibility_mode, status, lease_id, lease_owner,
  lease_expires_at, attempt, output_prefix, created_at, updated_at
)
backtest_events(task_id, event_seq, phase, progress_pct, message, metrics_json, created_at)
quality_gates(
  id, backtest_task_id, gate_type, status, coverage_pct,
  summary_ref, override_by, override_reason, created_at
)
bot_runtime_snapshots(
  id, bot_id, launch_manifest_id, observed_config_ref,
  drift_status, observed_at
)
deployments(id, source_task_id, target_bot_id, launch_manifest_id, mode, created_at)
idempotency_keys(
  scope, idem_key, request_hash, response_status, response_body,
  resource_id, expires_at, created_at
)
audit_logs(
  id, actor_id, action, target_type, target_id, idempotency_key,
  request_hash, result_hash, prev_hash, entry_hash,
  before_ref, after_ref, created_at
)
```

说明：

- `bots` 与 `BotMeta` 统一通过 `credential_id` 引用凭据
- `running_launch_ref` 指向当前实际运行清单，不再把配置来源拆散存于 `bots`
- `strategy_revisions` 负责保存 `INTERFACE_VERSION`、策略版本与目标 Freqtrade 版本
- `launch_manifests` 负责关闭 CLI / 环境变量 / 配置文件优先级导致的配置漂移
- `data_snapshots` 与 `pairlist_snapshots` 负责冻结回测输入数据面
- 不再在 `bots` 表中混放加密凭据 blob

### 7.3 对象存储布局

```text
strategies/{sha256}/bundle.tar.gz
strategies/{sha256}/manifest.json
strategies/{sha256}/dependencies.lock
configs/{sha256}.json
pairlists/{sha256}.json
launch-manifests/{id}.json
data-snapshots/{id}/manifest.json
backtests/{task_id}/report.zip
backtests/{task_id}/report.meta.json
backtests/{task_id}/signals.pkl
backtests/{task_id}/analysis/*
backtests/{task_id}/quality/lookahead.json
backtests/{task_id}/quality/recursive.json
audit/{yyyy}/{mm}/{audit_id}.json
```

说明：

- 原始 OHLCV 文件最终仍需落到 Worker 可访问的本地 `datadir`
- 对象存储保存的是清单、快照和可迁移产物，不要求直接替代 Freqtrade 的本地数据目录语义

### 7.4 FreqAI 数据约定

- `&*`：预测目标列
- `&*_mean` / `&*_std`：目标统计值
- `do_predict`：预测可用性标记
- `DI_values`：DI 值
- `%%*`：允许回传前端绘图的特征列

明确说明：

- `%*` 不作为前端默认展示字段
- 只有 `%%*` 才作为稳定绘图输入

---

## 8. 前端设计

### 8.1 路由

```text
/login
/dashboard
/bots
/bots/:id/overview
/bots/:id/trades
/bots/:id/charts
/bots/:id/config
/bots/:id/freqai
/backtests
/backtests/:id
/deployments
/settings
```

### 8.2 页面分层

- **Dashboard**：多 Bot 总览
- **Bot Overview**：版本、模式、收益、开放交易
- **Charts**：运行时 K 线与 WS 事件
- **Config**：运行参数编辑器
- **Backtests**：任务列表与结果详情
- **FreqAI**：条件化可见页面

### 8.3 关键组件

| 组件 | 说明 |
|------|------|
| `<BotStateBadge>` | online / degraded / offline |
| `<OpenTradeTable>` | 当前开放交易 |
| `<ProfitSummaryCard>` | 收益概览 |
| `<RuntimeConfigEditor>` | 运行参数编辑器 |
| `<BacktestTaskTable>` | 回测任务列表 |
| `<BacktestReportView>` | 回测摘要与标签统计 |
| `<FreqAIPredictionChart>` | 条件化 FreqAI 图表 |

### 8.4 交互约束

- 不在 UI 中提供“拖拽生成策略 Python”入口
- 所有条件能力必须显示前置条件
- 所有 reload / publish 操作必须在结果页显式回读验证

---

## 9. 安全设计

### 9.1 凭据

- Bot `username` / `password` / `ws_token` 统一放入 `bot_credentials`
- 不在 Hub 日志中记录上游凭据
- 不把当前本地 `config.json` 中的敏感值写入设计文档

#### 9.1.1 加密方案

- 每条 `bot_credentials` 记录生成独立 DEK
- 使用 `AES-256-GCM` 加密 `username` / `password` / `ws_token`
- DEK 由 KEK 包裹后存入 `dek_wrapped`
- KEK 来源：
  - 生产：KMS / Vault
  - 单机：`HUB_MASTER_KEY`
- 记录 `key_version` 以支持轮换

#### 9.1.2 解密时机

- 仅在发起上游认证或建立 WS 连接前做 Just-in-time 解密
- 明文不落库
- 明文不写日志
- 内存态凭据绑定短 TTL，连接失效后主动清理

### 9.2 传输

- 生产环境使用 HTTPS / WSS
- Hub 与 Bot 默认部署在私网
- 当前本地 compose 已将 Freqtrade 端口绑定为 `127.0.0.1:8080:8080`

### 9.3 权限

- `viewer`：只读
- `operator`：可执行 start/stop/reload/backtest
- `admin`：可管理 Bot 与发布 live

### 9.4 审计
所有写操作进入 append-only 审计链：

- `request_hash = sha256(canonical_request_json)`
- `result_hash = sha256(canonical_result_json)`
- `entry_hash = sha256(prev_hash + request_hash + result_hash + metadata)`

大对象快照不直接塞进表里，而写入对象存储，表中仅保留 `before_ref` / `after_ref`。

### 9.5 幂等
以下 API 强制要求 `Idempotency-Key`：

- `POST /api/hub/v1/data-snapshots`
- `POST /api/hub/v1/pairlists/resolve`
- `POST /api/hub/v1/backtests`
- `POST /api/hub/v1/backtests/{taskId}/validations/lookahead`
- `POST /api/hub/v1/backtests/{taskId}/validations/recursive`
- `POST /api/hub/v1/backtests/{taskId}/publish/dry-run`
- `POST /api/hub/v1/backtests/{taskId}/publish/live`
- `POST /api/hub/v1/bots/{id}/actions/start`
- `POST /api/hub/v1/bots/{id}/actions/stop`
- `POST /api/hub/v1/bots/{id}/actions/pause`
- `POST /api/hub/v1/bots/{id}/actions/reload-config`
- 条件启用的强制入场 / 强制出场

规则：

- 相同 `Idempotency-Key` + 相同 `request_hash`：返回首次响应
- 相同 `Idempotency-Key` + 不同 `request_hash`：返回 `409 IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_PAYLOAD`
- 幂等记录默认保留 24h

### 9.6 风险操作保护
以下操作在 UI 中必须二次确认：

- 发布到 live
- 停止 live bot
- 强制入场 / 强制出场
- 覆盖配置快照

---

## 10. 部署与运维

### 10.1 当前本地基线

当前工作区的 `docker-compose.yml` 仅启动：

- 1 个 `freqtrade trade` 容器
- 挂载 `./user_data:/freqtrade/user_data`
- 监听 `127.0.0.1:8080`

这意味着当前环境已适合做：

- 交易运行监控
- API/WS 聚合
- dry-run 观察

但还未适合做：

- 独立回测任务队列
- webserver mode 回测 UI
- FreqAI 监控
- live 发布

### 10.2 推荐扩展部署

```yaml
services:
  hub-gateway:
  hub-web:
  postgres:
  redis:
  minio:
  freqtrade-data-worker:
  freqtrade-dryrun-a:
  freqtrade-live-a:
  freqtrade-backtest-worker:
```

说明：

- `freqtrade-data-worker` 负责下载、补齐和预热历史数据
- Worker 共享 `market-data` 卷，或从对象存储把 `data_snapshot` 同步到本地 `datadir`

### 10.3 从 dry-run 切换到 live

1. 复制 dry-run 配置为 live 配置
2. 设置 `dry_run=false`
3. 配置真实交易所密钥
4. 使用独立数据库
5. 使用独立 bot_name 与端口
6. 启动 live bot
7. Hub 重新注册 live bot

---

## 11. 里程碑

### M1：聚合与监控

- Bot 注册与认证
- `/status` `/count` `/profit` `/locks` `/pair_candles` 聚合
- Message WebSocket 聚合
- Dashboard 与 Bot 总览页面

**验收标准**

- 可稳定接入当前本地 `2026.3` dry-run Bot
- 能看到开放交易、收益、锁、K 线与实时事件

### M2：运行参数管理

- 运行参数编辑器
- JSON Schema 校验
- Launch Manifest
- `reload_config` 流程
- 生效后 `show_config` 回读确认
- 配置漂移检测

**验收标准**

- 可在 UI 完成“修改配置快照 -> reload -> 回读生效 -> 标记 drift / no-drift”

### M3：回测任务系统

- 历史数据快照
- pairlist 固化
- Backtest Worker
- 回测任务队列
- claim / lease / heartbeat / events / complete 协议
- 结果目录管理
- 对象存储上传与下载
- `publishable` / `exploratory` 区分
- 回测结果详情与对比

**验收标准**

- 可在 UI 完成“准备数据 -> 提交回测 -> 查看结果 -> 识别 publishable 状态”

### M4：FreqAI 条件增强

- FreqAI 启用检测
- `&*` / `do_predict` / `DI_values` 展示
- 条件化特征图与训练状态页

**验收标准**

- 对接启用 FreqAI 的 Bot 后，UI 能显示预测与置信辅助信息

### M5：live 发布与审计

- live 发布流程
- lookahead / recursive 质量闸门
- RBAC
- 审计日志
- API 幂等
- 部署文档

**验收标准**

- 可在受控权限下完成“质量验证通过 -> dry-run 发布 -> live 发布”的发布编排

---

## 12. 风险与缓解

| 风险 | 等级 | 缓解措施 |
|------|------|---------|
| 官方文档与当前版本行为漂移 | 高 | 以运行时探测结果覆盖文档假设，记录 capability snapshot |
| 将代码能力误建模为配置能力 | 高 | 严格限制运行参数编辑器字段范围 |
| 当前 `trade` 模式不支持回测相关端点 | 高 | 回测强制走独立 Worker |
| CLI Worker 失联导致任务悬挂 | 高 | lease + heartbeat + 超时回收 |
| 历史数据未准备好或 startup buffer 不足 | 高 | `data_snapshot` + `startup_buffer_candles` 显式建模 |
| 动态 pairlist 导致回测不可复现 | 高 | 先固化 `pairlist_snapshot`，再进入 `publishable` 回测 |
| 回测缓存复用导致旧结果混入发布评审 | 高 | `publishable` 回测强制 `--cache none` |
| 多副本重复建立上游 WS 连接 | 高 | Redis owner lease，单 Bot 单主 |
| 多副本缓存不一致 | 高 | Redis L2 + 失效广播 + version 校验 |
| 分布式策略目录漂移 | 高 | 运行时只消费不可变 `strategy_ref` 包 |
| 配置文件、环境变量与 CLI 优先级导致运行态漂移 | 高 | `launch_manifest` + `show_config` 回读对账 |
| Alpha 接口行为变动导致 UI 误判 | 中 | Alpha 接口只作增强，不作为审计与发布真相源 |
| `force_entry_enable` 未开启导致强制入场失败 | 中 | UI 先读取 `show_config.force_entry_enable` 再决定是否展示 |
| FreqAI 特征列不可见 | 中 | 只依赖 `%%*`、`&*`、`do_predict`、`DI_values` |
| live 与 dry-run 共用数据库 | 高 | 发布流程强制独立 DB 校验 |
| 网关成为单点 | 中 | 无状态设计，可水平扩展 |

---

## 13. 附录

### 附录 A：当前 2026.3 本地运行态摘要

- 模式：`dry_run`
- 交易模式：`spot`
- 策略：`SampleStrategy`
- `force_entry_enable=false`
- `enable_openapi=false`
- 当前已观察到 WebSocket 成功连接
- 当前已观察到 1 笔 open trade

### 附录 B：为何删除“可视化策略编辑器”
原稿将 `informative_pairs` 视为可配置 JSON 字段，这与官方 `Strategy Customization` 文档不符。故本版改为 **运行参数编辑器**，只管理官方配置层字段。

### 附录 C：为何回测不再绑定 `.last_result.json`
`.last_result.json` 在生态里确实常见，但它不应作为本文档唯一正式契约。本版统一使用“Hub 自己为每个任务分配输出目录并追踪产物”的方式，避免对弱稳定文件名耦合。

### 附录 D：版本记录

| 版本 | 日期 | 变更 |
|------|------|------|
| v0.1 | 2026-04-22 | 初版骨架 |
| v0.2 | 2026-04-22 | 扩展架构、API、时序图与模块设计 |
| v0.3 | 2026-04-22 | 按官方 stable 能力与当前本地 `2026.3` 运行态重新收敛，移除不成立承诺 |
| v0.4 | 2026-04-22 | 补充 CLI Worker 协议、分布式一致性、对象存储、凭据模型统一、审计与幂等设计 |
| v0.5 | 2026-04-22 | 补充历史数据平面、回测可复现性、质量闸门、launch manifest、配置漂移与兼容性元数据 |
