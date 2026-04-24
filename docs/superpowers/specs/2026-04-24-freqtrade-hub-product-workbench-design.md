# Freqtrade Hub 产品化工作台设计

> 日期：2026-04-24  
> 状态：设计已确认，待实施计划化  
> 依据：`2026-04-22-freqtrade-hub-design.md`、`2026-04-22-freqtrade-hub-implementation-plan.md`、当前 `hub/` 与 `hub/web/` 代码  
> 决策：前端改用 Ant Design；采用完整产品化工作台方案；前端所需缺失公开 Hub API 同步补齐后端真实实现  

## 1. 目标

当前 `hub/web` 已有登录、Dashboard、Bot 详情、运行参数、回测、部署、FreqAI 等页面骨架，但多数页面只满足最小测试点，没有完整落地设计文档中的工作台能力。

本设计将 Freqtrade Hub 前端重构为一个面向多 Bot 运维、回测复盘、发布治理和条件化 FreqAI 观测的产品化工作台，并同步补齐前端必须调用但后端缺失的公开 Hub API。

## 2. 范围

### 2.1 本轮实现范围

- 使用 Ant Design 构建完整企业控制台式信息架构。
- 完整实现 `/login`、`/dashboard`、`/bots`、`/bots/:id/*`、`/data`、`/backtests`、`/deployments`、`/settings`。
- 前端只调用真实 `/api/hub/v1` 公开 API。
- 若前端工作台必须调用的公开 API 缺失，则在后端补齐真实 handler / service / tests。
- Bot 操作、运行参数 reload、回测创建、质量闸门、dry-run 发布、live 发布、数据快照、pairlist resolve 等写操作必须使用 `Idempotency-Key`。
- 所有条件能力必须展示前置条件、错误码和真实状态，不隐藏失败。

### 2.2 不在本轮范围

- 不新增策略 Python 可视化生成器。
- 不扩展新的 Worker 内部能力；已有 Worker 任务模型继续使用。
- 不把 Freqtrade 私有文件格式当作唯一前端契约。
- 不在前端使用 mock、stub、placeholder 数据伪装后端能力。
- 不把上游 Bot 凭据持久化到前端存储。

## 3. 技术决策

### 3.1 前端技术栈

- React 保持 `18.3`。
- TypeScript 保持 `strict: true`。
- 路由继续使用 `react-router-dom`。
- REST 查询继续使用 `@tanstack/react-query`。
- 状态继续使用 `zustand`。
- HTTP 继续使用原生 `fetch` 封装，禁止引入 `axios`。
- 组件库改为 `antd@6`。
- 图标改为 `@ant-design/icons`。
- 图表保留 `recharts`，用于 K 线、收益曲线、FreqAI 曲线等数据图。

Ant Design 官方 React 文档说明其面向企业级 Web 应用，提供 TypeScript 类型、国际化和主题定制能力；v6 迁移说明要求 React 18+，当前项目 React 18.3 满足要求：

- https://ant.design/docs/react/introduce/
- https://ant.design/docs/react/migration-v6/

### 3.2 视觉方向

界面采用高密度、克制、面向运维与量化复盘的企业工作台风格：

- 侧边导航承载主模块。
- 顶部状态条显示用户角色、WS 状态、环境、API 版本和最近告警。
- 主区域使用表格、统计块、详情抽屉和操作弹窗组织信息。
- 不使用营销式 hero 页面，不使用大面积装饰背景。
- 保留 `data-testid`，保证现有测试风格可延续。

## 4. 信息架构

### 4.1 路由

```text
/login
/dashboard
/bots
/bots/:id/overview
/bots/:id/trades
/bots/:id/charts
/bots/:id/config
/bots/:id/freqai
/data
/data/snapshots/:id
/data/pairlists/:id
/data/launch-manifests/:id
/backtests
/backtests/:taskId
/deployments
/deployments/:id
/settings
```

### 4.2 模块职责

| 模块 | 职责 |
| --- | --- |
| Auth | 登录、刷新、登出、角色信息、401 自动刷新一次 |
| AppShell | Ant Design Layout、Menu、Breadcrumb、全局错误态、WS 状态 |
| Dashboard | 聚合 KPI、Bot 状态、收益、事件、待处理质量闸门入口 |
| Bots Registry | Bot 列表、注册、编辑、删除、start/stop/pause/reload |
| Bot Workspace | 单 Bot 运行态、开放交易、锁、收益、K 线、事件、运行参数、FreqAI |
| Data Center | data snapshots、pairlist resolve/detail、launch manifest detail |
| Backtests | 创建任务、任务列表、进度、结果、质量闸门、发布条件 |
| Deployments | dry-run/live 发布历史、部署详情、drift、manifest 追溯 |
| Settings | 当前用户、角色、能力矩阵、运行环境只读信息 |

## 5. 后端 API 设计

### 5.1 已存在且前端必须接入的公开 API

```http
POST /api/hub/v1/auth/login
POST /api/hub/v1/auth/refresh

GET    /api/hub/v1/bots
POST   /api/hub/v1/bots
GET    /api/hub/v1/bots/{id}
PATCH  /api/hub/v1/bots/{id}
DELETE /api/hub/v1/bots/{id}
POST   /api/hub/v1/bots/{id}/actions/{action}
GET    /api/hub/v1/bots/{id}/status
GET    /api/hub/v1/bots/{id}/count
GET    /api/hub/v1/bots/{id}/profit
GET    /api/hub/v1/bots/{id}/locks
GET    /api/hub/v1/bots/{id}/candles
GET    /api/hub/v1/bots/{id}/config
PUT    /api/hub/v1/bots/{id}/config/runtime
POST   /api/hub/v1/bots/{id}/config/reload

GET /api/hub/v1/aggregate/open-trades
GET /api/hub/v1/aggregate/profit
GET /api/hub/v1/ws

POST /api/hub/v1/data-snapshots
GET  /api/hub/v1/data-snapshots
GET  /api/hub/v1/data-snapshots/{id}
POST /api/hub/v1/pairlists/resolve
GET  /api/hub/v1/pairlists/{id}
GET  /api/hub/v1/launch-manifests/{id}

POST /api/hub/v1/backtests
GET  /api/hub/v1/backtests
GET  /api/hub/v1/backtests/{id}
GET  /api/hub/v1/backtests/{id}/validations
POST /api/hub/v1/backtests/{id}/validations/{gate}
POST /api/hub/v1/backtests/{id}/publish/dry-run
POST /api/hub/v1/backtests/{id}/publish/live

GET /api/hub/v1/deployments
GET /api/hub/v1/deployments/{id}

GET /api/hub/v1/bots/{id}/freqai/summary
```

### 5.2 需要补齐的公开 API

#### FreqAI 只读扩展

```http
GET /api/hub/v1/bots/{id}/freqai/predictions
GET /api/hub/v1/bots/{id}/freqai/training
GET /api/hub/v1/bots/{id}/freqai/features
```

行为要求：

- 未启用 FreqAI 时返回 `409 FEATURE_NOT_ENABLED`。
- 当前运行态不能提供真实数据时返回 `409 FEATURE_NOT_AVAILABLE_IN_MODE`。
- `features` 只返回可稳定绘图的 `%%*` 字段，不返回 `%*` 字段。
- 不伪造模型指标、训练次数或预测序列。

#### 质量闸门 override

```http
POST /api/hub/v1/backtests/{id}/validations/{gateId}/override
```

行为要求：

- 仅 admin 可调用。
- 请求体必须包含非空 `reason`。
- 成功后写入审计链。
- 回测详情重新读取 `GET /validations` 后必须能看到 override 状态。

#### Backtest 详情字段补齐

`GET /api/hub/v1/backtests/{id}` 需要面向前端补充：

```json
{
  "task_id": "uuid",
  "task_type": "backtest",
  "status": "queued|running|completed|failed",
  "launch_manifest_id": "uuid",
  "data_snapshot_id": "uuid",
  "strategy_ref": "s3://...",
  "events": [
    {
      "event_seq": 1,
      "phase": "running",
      "progress_pct": 42,
      "message": "..."
    }
  ],
  "result": {
    "metrics": {},
    "artifact_prefix": "backtests/{task_id}/"
  }
}
```

缺失事件或产物时返回空数组或 `null`，不得编造指标。

#### Data / Pairlist / Manifest 展示字段补齐

工作台需要以下稳定字段：

- `data_snapshots`: `id`、`exchange`、`trading_mode`、`timeframes`、`candle_types`、`timerange`、`pairlist_snapshot_id`、`startup_buffer_candles`、`status`、`datadir_ref`、`created_at`。
- `pairlists`: `id`、`source_type`、`pair_count`、`pairlist_ref`、`created_at`。
- `launch_manifests`: `id`、`strategy_revision_id`、`config_ref`、`data_snapshot_id`、`pairlist_snapshot_id`、`image_digest`、`target_freqtrade_version`、`created_at`。

## 6. 前端页面设计

### 6.1 AppShell

使用 Ant Design：

- `ConfigProvider`：中文 locale、主题 token。
- `App`：message、notification、modal 上下文。
- `Layout`：Sider + Header + Content。
- `Menu`：主导航。
- `Breadcrumb`：模块上下文。
- `Alert`：全局 WS 断连、认证过期、API 能力不可用。

### 6.2 登录页

组件：

- `Form`
- `Input`
- `Input.Password`
- `Button`
- `Alert`

行为：

- 登录成功后保存到 `sessionStorage` 的 `hub-auth`。
- 错误码 `INVALID_CREDENTIALS` 显示“用户名或密码错误”。
- 不持久化任何 Bot 上游凭据、`ws_token` 或 `freqtrade_` 字段。

### 6.3 Dashboard

组件：

- `Statistic`
- `Card`
- `Table`
- `Tag`
- `Timeline`
- `Alert`

功能：

- 展示总开放交易、总收益、在线 Bot 数、待处理质量闸门、drift 告警。
- Bot 列表支持状态筛选、模式筛选、行点击进入工作区。
- WS 事件实时进入事件流；断线后显示横幅。

### 6.4 Bots Registry

组件：

- `Table`
- `Drawer`
- `Form`
- `Modal.confirm`
- `Dropdown`
- `Tag`

功能：

- 创建 Bot：录入 `name`、`base_url`、`ws_base_url`、`mode`、上游 credentials。
- 编辑 Bot：允许更新 `name`、`base_url`、`ws_base_url`。
- 删除 Bot：admin 可见，必须确认。
- Bot actions：start、stop、pause、reload-config；成功后回读状态。
- 凭据字段只提交后端，不回显。

### 6.5 Bot Workspace

子页：

- Overview：版本、模式、运行态、策略、周期、收益、开放交易、锁。
- Trades：开放交易表。
- Charts：K 线、最近 WS 事件、交易对与 timeframe 控制。
- Config：运行参数白名单编辑、JSON 输入、diff、reload 回读、drift 提示。
- FreqAI：summary、predictions、training、features；未启用时显示前置条件。

### 6.6 Data Center

组件：

- `Tabs`
- `Table`
- `Drawer`
- `Form`
- `Descriptions`

功能：

- Data snapshots 列表、创建、详情。
- Pairlist resolve：从静态 pairs 或 Bot 解析生成快照。
- Pairlist detail 展示 `source_type`、`pair_count`、对象存储引用。
- Launch Manifest detail 展示策略、配置、数据、pairlist、镜像和目标版本。

### 6.7 Backtests

组件：

- `Steps`
- `Table`
- `Drawer`
- `Timeline`
- `Progress`
- `Tabs`
- `Alert`
- `Modal`

功能：

- 创建向导：选择 launch manifest、data snapshot、strategy ref。
- Data snapshot 非 ready 时禁止创建，后端返回 `DATA_SNAPSHOT_NOT_READY`。
- 详情展示任务状态、事件、产物、metrics、质量闸门。
- `not_publishable` 时禁用发布按钮并显示 reason。
- admin 可见质量闸门 override，必须填写 reason。

### 6.8 Deployments

组件：

- `Segmented`
- `Table`
- `Descriptions`
- `Alert`
- `Modal`

功能：

- dry-run / live tab 过滤。
- 部署详情展示 launch manifest、config ref、data snapshot、pairlist snapshot、image digest、target version。
- `drift_status=="drift"` 时展示橙色横幅。
- dry-run 发布普通确认。
- live 发布仅 admin 可见，必须输入 `PUBLISH LIVE`。

### 6.9 Settings

组件：

- `Descriptions`
- `Table`
- `Tag`

功能：

- 展示当前用户和角色。
- 展示 API 能力矩阵。
- 展示运行环境只读信息。
- 不提供明文密钥管理。

## 7. 权限与错误处理

### 7.1 角色矩阵

| 操作 | viewer | operator | admin |
| --- | --- | --- | --- |
| 查看 Dashboard / Bot / Backtest / Deployment | 是 | 是 | 是 |
| Bot start / stop / pause / reload | 否 | 是 | 是 |
| 创建 data snapshot / pairlist / backtest | 否 | 是 | 是 |
| dry-run publish | 否 | 是 | 是 |
| live publish | 否 | 否 | 是 |
| Bot delete | 否 | 否 | 是 |
| quality gate override | 否 | 否 | 是 |

### 7.2 错误码映射

| 错误码 | 前端行为 |
| --- | --- |
| `BOT_AUTH_EXPIRED` | Bot 工作区显示重新授权横幅 |
| `FEATURE_NOT_ENABLED` | 条件能力空态并显示启用前提 |
| `FEATURE_NOT_AVAILABLE_IN_MODE` | 显示当前运行模式不可用 |
| `IDEMPOTENCY_KEY_REQUIRED` | 写操作失败提示，保留用户输入 |
| `DATA_SNAPSHOT_NOT_READY` | 禁止创建回测并提示数据快照未 ready |
| `BACKTEST_NOT_PUBLISHABLE` | 禁止发布并显示 publishability reason |
| `QUALITY_GATE_FAILED` | 质量闸门失败，admin 可 override |
| `CONFIG_DRIFT_DETECTED` | 部署详情和 Bot 配置页展示 drift 警告 |

## 8. 测试与验收

### 8.1 后端测试

新增或更新 Go 测试覆盖：

- FreqAI predictions/training/features 未启用返回 `FEATURE_NOT_ENABLED`。
- FreqAI features 不返回 `%*` 字段。
- Quality gate override 非 admin 返回 403，空 reason 返回 400，成功后审计写入。
- Backtest detail 返回 events、metrics、artifact_prefix。
- Data / pairlist / manifest 响应字段满足前端展示需求。

验收命令：

```bash
cd hub && go test ./...
```

### 8.2 前端测试

新增或更新 Vitest 覆盖：

- AntD AppShell 路由和权限菜单。
- API client 错误 envelope、网络错误、401 refresh 一次重试。
- viewer / operator / admin 按钮可见性。
- Bot actions 成功后 invalidate 并回读状态。
- Runtime Config 非法 JSON 禁提交，后端字段错误映射，diff 展示。
- Backtest not_publishable 禁止发布。
- Live publish 需要 admin 和确认词。
- FreqAI 未启用空态和 `%*` 字段过滤。

验收命令：

```bash
cd hub/web && pnpm test
cd hub/web && pnpm lint
cd hub/web && pnpm build
```

### 8.3 Playwright 冒烟

覆盖关键用户流：

- 登录后 Dashboard 出现至少一个 Bot 行。
- 进入 Bot 详情后建立 WS 连接并显示运行态。
- 进入 Backtest 详情后显示 publishability。
- Deployments 切换 live tab 后 URL 包含 `mode=live`。
- admin live publish 确认词错误时不调用发布 API。

## 9. 实施拆分

后续实施计划按以下原子切片拆分：

1. Ant Design 基础设施、AppShell、Auth、API client、错误态、权限组件。
2. Dashboard 与 Bots Registry，包含 Bot CRUD、actions 和状态回读。
3. Bot Workspace，包含 Overview、Trades、Charts、Runtime Config、FreqAI。
4. Data Center，包含 data snapshots、pairlist、launch manifest。
5. Backtests，包含创建向导、详情、事件、产物、质量闸门和 override。
6. Deployments，包含 dry-run/live 发布、部署历史、drift 和追溯。

每个切片必须同时提交配套测试，且只包含一个可回滚的逻辑变更点。

## 10. 自检

- 无 `TODO`、`TBD`、stub 或 mock 设计。
- 范围聚焦公开 Hub API 与产品化工作台，不扩展策略代码生成。
- Ant Design 决策与当前 React 版本兼容。
- 所有前端能力均有明确 API 来源或后端补齐要求。
- 条件能力和失败态均要求显式展示，不静默兜底。
