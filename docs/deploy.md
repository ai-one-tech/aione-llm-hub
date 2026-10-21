# 部署说明

后端打包为一个 Docker 镜像，**同时托管前端静态资源**；数据库使用**已有的 PostgreSQL**（版本 > 12，需支持分区表与行级安全），镜像不含数据库。

## 1. 构建镜像

```bash
docker build -t aione-llm-hub .
```

镜像内容：`/app/hub`（服务）、`/app/migrate`（迁移工具）、`/app/migrations`、`/app/web`（前端产物）、`/app/env`（五个环境的 `.env.<APP_ENV>`）。以非 root 用户运行，监听 `:8080`。

## 2. 配置

配置优先级：**进程环境变量 > 设置文件 `settings.<APP_ENV>.json` > `.env.<APP_ENV>` 文件 > 代码默认值**。

管理端「系统设置」页面保存的修改写入 `ENV_DIR` 下的 `settings.<APP_ENV>.json`（权限 0600，含敏感值，已加入 `.gitignore`），不会改动 `.env.<APP_ENV>`：

- 即时生效：`LOG_LEVEL`、`LOG_RETENTION_DAYS`（下一轮分区维护起算）、`SESSION_TTL_HOURS`（仅新会话）、`MAX_REQUEST_BODY_BYTES`；其余参数保存后需重启服务。
- 被进程环境变量设置的参数在页面上锁定，只能在部署侧修改。
- 镜像中 `/app/env` 已对运行用户 `app` 授权可写；若把卷挂载到 `/app/env`，需保证该卷对 `app` 用户可写，并把实际的 `.env.<APP_ENV>` 一并放入卷中。目录不可写时保存会报错，但不影响运行。
- 多实例部署时设置只对接收请求的实例生效，需逐个实例修改。
- 回滚：删除 `settings.<APP_ENV>.json` 并重启即可恢复为仅由 `.env` / 环境变量决定的配置。

- `APP_ENV` **必须显式指定**，取值 `local-dev` / `local-uat` / `local-prod` / `uat` / `prod`；未设置或非法时启动失败，不会回退到默认环境。
- 仓库内各 `.env.<APP_ENV>` 文件会随镜像一起发布，**不要在其中存放真实密钥**；`uat` / `prod` 的数据库连接串、`SESSION_SECRET`、`ADMIN_ACCOUNTS` 请用环境变量或 Secret 注入覆盖。
- 配置不支持热加载，修改后需重启服务。

| 变量 | 必填 | 说明 |
|---|---|---|
| `APP_ENV` | 是 | 运行环境 |
| `DATABASE_URL` | 是 | PostgreSQL 连接串（应用账号需是**非超级用户**，否则行级安全不生效） |
| `SESSION_SECRET` | 是 | 会话签名密钥，建议 ≥ 32 位随机串，各环境使用不同的值 |
| `ADMIN_ACCOUNTS` | 是 | 管理端账号 JSON 数组，密码为 bcrypt 哈希 |
| `HTTP_ADDR` | 否 | 监听地址，默认 `:8080` |
| `DB_MAX_CONNS` | 否 | 连接池上限，默认 10 |
| `LOG_RETENTION_DAYS` | 否 | 调用日志保留天数，默认 30 |
| `LOG_QUEUE_SIZE` | 否 | 日志异步队列容量，默认 10000 |
| `MAX_REQUEST_BODY_BYTES` | 否 | 调用入口请求体上限，默认 1048576 |
| `SESSION_TTL_HOURS` | 否 | 管理端会话有效期，默认 12 |
| `SWAGGER_ENABLED` | 否 | 是否开放 `/swagger/index.html`，`prod` / `local-prod` 默认关闭 |
| `WEB_DIST_DIR` | 否 | 前端静态资源目录，镜像内默认 `/app/web`；留空则不托管 |
| `CONFIRM_PROD` | `local-prod` 必填 | 本机连接生产资源时需显式设为 `true` |

### 生成管理员密码哈希

使用仓库自带的工具（与服务端校验使用同一个 bcrypt 实现）：

```bash
cd apps/server && go run ./cmd/hashpw      # 交互输入密码，输出哈希
```

写入 `.env` 时哈希含 `$`，整个值需用**单引号**包裹；写入 docker compose 时 `$` 要写成 `$$`：

```
ADMIN_ACCOUNTS='[{"username":"admin","password_hash":"$2a$10$..."}]'
```

## 3. 数据库准备

1. 创建数据库与**普通（非超级用户）**应用账号，授予该库的建表与读写权限。
2. 执行迁移（首次部署与每次升级后各执行一次）：

```bash
docker run --rm -e APP_ENV=prod -e DATABASE_URL=... -e SESSION_SECRET=x -e 'ADMIN_ACCOUNTS=[]' \
  --entrypoint /app/migrate aione-llm-hub up
```

服务启动时会校验迁移版本，**落后或处于 dirty 状态会拒绝启动**；服务不会自动执行迁移。
调用日志按日分区，启动时会同步创建今天起的分区，并由后台任务每小时维护（创建未来分区、删除过期分区），无需 `pg_partman`。

## 4. 运行

```bash
docker run -d --name aione-llm-hub -p 8080:8080 \
  -e APP_ENV=prod \
  -e DATABASE_URL='postgres://user:***@db-host:5432/aione_llm_hub?sslmode=disable' \
  -e SESSION_SECRET='<随机串>' \
  -e ADMIN_ACCOUNTS='[{"username":"admin","password_hash":"$2a$10$..."}]' \
  aione-llm-hub
```

也可参考 `docker-compose.example.yml`。健康检查：`GET /healthz`。

- 管理后台：`http://<host>:8080/`
- 调用入口：`POST /v1/chat/completions`、`POST /v1/responses`、`GET /v1/models`，鉴权为 `Authorization: Bearer <API Key>`
- 若置于反向代理之后，**务必关闭对 SSE 响应的缓冲**（nginx：`proxy_buffering off;`），并把读超时设得足够长；网关已设置 `X-Accel-Buffering: no`。

## 5. 优雅停机与日志丢失

服务收到 `SIGTERM` 后先停止接收请求，再把日志队列里尚未落库的事件尽力写入（最长 10 秒）。进程被 `kill -9` 或崩溃时，队列内未落库的日志会丢失，这是设计文档中已确认的取舍；可通过监控日志中的“调用日志队列已满”告警观察积压。

## 6. 单实例限制

Scene 生效版本与 API Key 使用进程内缓存（TTL 60 秒，变更时主动失效）。**一期按单实例部署**；多实例时，其他实例最长有 60 秒的不一致窗口，后续可引入版本号轮询或消息通知。
