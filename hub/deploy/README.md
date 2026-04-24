# Hub 运维 Runbook

以下命令都在仓库根目录执行。

## 启动

```bash
cp .env.example .env
docker compose up --build
docker compose -f hub/deploy/docker-compose.dev.yml up -d
```

默认账号：

- Hub 管理员：`admin / admin123456`
- Freqtrade API：`ftbot / ftbotpass`

## 迁移

```bash
make -C hub migrate-up
```

`hub-migrate` 是数据库迁移唯一入口；不要再单独执行旧的迁移命令。

## 本地运行

```bash
cp .env.example .env
docker compose -f docker-compose.yml -f docker-compose.dev.yml up --build
make -C hub run-hub
```

## 说明

- `hub-data-worker` 与 `hub-backtest-worker` 使用独立命名卷 `hub_worker_user_data`，和根目录 `./user_data` 的 Freqtrade 数据分离。
- 基础模式下，`hub-web` 通过 Nginx 只代理 `/api/hub/v1`（含 `/api/hub/v1/ws`），不会暴露 `/api/hub/internal`。
- 开发模式下，`hub-web` 是 Vite dev server，`/api/hub` 请求通过前端开发代理转发到 Gateway，仅用于本地联调。

## 排障

### Gateway owner 锁

如果只有一个实例持续接管 bot 监控，先检查 Redis 是否可达，再确认 owner lease 是否因为实例异常退出而残留。可以重启 Gateway 观察 owner 重新竞选，必要时清理本地 Redis 再重新启动依赖栈。

### WS 重连

如果 `/api/hub/v1/ws` 没有持续收到事件，先确认浏览器访问的是 Web 暴露的 `/api/hub/v1/ws`，再检查 Gateway 与上游 Freqtrade WS 是否可达。前端会自动重连，但如果 Gateway 到上游的桥接没有 owner 身份或上游鉴权过期，重连不会恢复事件流。

### 回测 worker 租约过期

如果回测任务长时间停留在 `claimed` 或重复被重新领取，先核对 worker 进程是否还在续租，再检查对象存储或数据库写入是否阻塞。租约过期通常意味着 worker 卡死、网络抖动，或者任务执行时间超过续租周期。

### S3 访问权限

如果 artifact 上传失败，优先核对 `HUB_S3_ENDPOINT`、`HUB_S3_ACCESS_KEY`、`HUB_S3_SECRET_KEY`、`HUB_S3_BUCKET`，并确认 `HUB_S3_BUCKET` 指向的 bucket 已创建。MinIO 凭据错误和 bucket 不存在都会表现为发布或回测产物写入失败。
