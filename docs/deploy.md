# 部署说明

后端打包为一个 Docker 镜像，**同时托管前端静态资源**；镜像不含数据库。数据库可以使用 `docker-compose.example.yml` 里**随部署一起启动的 PostgreSQL**，也可以使用**已有的 PostgreSQL**（版本 ≥ 13，需支持分区表与行级安全）。

## 0. 快速开始（docker compose，推荐）

```bash
cp docker-compose.example.yml docker-compose.yml
docker compose up -d
```

无需任何配置。启动后访问 `http://<host>:40001`，进入**首次安装向导**：

1. 设置超级管理员账号、密码，选择数据库：**本地数据库**（compose 内置的 PostgreSQL，无需填写连接信息）或**远程数据库**（地址、端口、用户、密码、库名、SSL 模式）；
2. 点「下一步」：服务端检测数据库连通性、版本（≥ 13）、账号是否为非超级用户、是否有建表权限、目标库是否已初始化、配置目录是否可写，全部无失败项才能继续；
3. 开始初始化：依次执行迁移、创建超级管理员、保存配置并在**不重启进程**的情况下切换为正常模式，页面实时展示进度；
4. 完成后点「进入首页」，用刚设置的账号登录。向导**只能使用一次**：初始化完成后 `/setup` 不再可进入，安装接口也不再存在。

要点：

- compose 内置数据库首次启动时会自动创建**非超级用户**应用账号与业务库（`deploy/postgres/init/01-app-role.sh`）。账号默认 `aione`、库默认 `aione_llm_hub`、密码默认 `aione_llm_hub`；数据库端口**不映射到宿主机**，仅 compose 内部网络可访问。这些默认值可通过 `.env` 或环境变量 `APP_DB_USER` / `APP_DB_PASSWORD` / `APP_DB_NAME` / `POSTGRES_ADMIN_PASSWORD` 覆盖，但**必须在首次启动前设置**——初始化脚本只在数据目录为空时执行，已有数据卷再改不会生效。密码建议只用字母和数字（会拼进连接串）。
- **目标库已初始化时**（库里已有管理员），检测步骤会要求二选一：**跳过数据库初始化**（保留现有数据与管理员，不创建向导里填的管理员，仍会应用未执行的迁移）或**清空所有数据并重新初始化**。清空**不可恢复**，需输入库名确认；它只删除该库当前 schema 下**当前数据库账号拥有的**表、视图、函数、序列与枚举类型，不会动其他账号的对象，但如果该账号还拥有本应用以外的表，也会一并清空，建议为本应用使用独立的库与账号。迁移处于 dirty 状态时只能选择清空。
- 向导产生的数据库连接串与会话密钥保存在 `hub-config` 卷中的 `settings.<APP_ENV>.json`（权限 0600）。重建容器不会再次进入向导；**删除 `hub-config` 卷会让服务回到安装模式**，向导会识别出该库已初始化，此时在向导里选择「跳过数据库初始化」即可接管原数据库（保留数据与管理员），或改用环境变量 `DATABASE_URL`（和 `SESSION_SECRET`）。
- `AUTO_MIGRATE=true`：升级镜像后服务启动时自动执行新增的迁移，无需手工执行迁移命令。
- `COOKIE_SECURE=false`：默认通过纯 HTTP 访问即可登录；启用 HTTPS（含反向代理终结 TLS）后请设为 `true`。
- **安装窗口的安全**：向导无需登录，初始化完成前**任何能访问该端口的人都能完成安装**，且「远程数据库」检测会让服务端去连接用户填写的地址。公网或不可信网络部署时，务必设置环境变量 `SETUP_TOKEN`（向导第一步需输入该令牌），或在完成安装前限制访问来源；未设置令牌时，启动日志会输出警告。检测接口另有限流（每个来源每分钟 10 次）与单并发限制。
- 安装阶段只支持**单实例**运行。

## 1. 构建镜像

```bash
docker build -t aione-llm-hub .
```

镜像内容：`/app/hub`（服务）、`/app/migrate`（迁移工具）、`/app/migrations`、`/app/web`（前端产物）、`/app/env`（五个环境的 `.env.<APP_ENV>`）。以非 root 用户运行，监听 `:40001`。

## 2. 配置

配置优先级：**进程环境变量 > 设置文件 `settings.<APP_ENV>.json` > `.env.<APP_ENV>` 文件 > 代码默认值**。

管理端「系统设置」页面保存的修改写入 `ENV_DIR` 下的 `settings.<APP_ENV>.json`（权限 0600，含敏感值，已加入 `.gitignore`），不会改动 `.env.<APP_ENV>`：

- 即时生效：`LOG_LEVEL`、`GLOBAL_DEBUG`（开启后所有网关调用都记录原始请求/响应日志，但不改变响应内容；响应附带 debug 仍需请求显式传 debug=true；默认关闭）、`LOG_RETENTION_DAYS`（下一轮分区维护起算）、`AUDIT_RETENTION_DAYS`（审计日志保留天数，0 为永久保留，下一次每日清理起生效）、`SESSION_TTL_HOURS`（仅新会话）、`MAX_REQUEST_BODY_BYTES`；其余参数保存后需重启服务。
- 被进程环境变量设置的参数在页面上锁定，只能在部署侧修改。
- 镜像中 `/app/env` 已对运行用户 `app` 授权可写；若把卷挂载到 `/app/env`，需保证该卷对 `app` 用户可写，并把实际的 `.env.<APP_ENV>` 一并放入卷中。目录不可写时保存会报错，但不影响运行。
- 多实例部署时设置只对接收请求的实例生效，需逐个实例修改。
- 回滚：删除 `settings.<APP_ENV>.json` 并重启即可恢复为仅由 `.env` / 环境变量决定的配置。

- `APP_ENV` **必须显式指定**，取值 `local-dev` / `local-uat` / `local-prod` / `uat` / `prod`；未设置或非法时启动失败，不会回退到默认环境。
- 仓库内各 `.env.<APP_ENV>` 文件会随镜像一起发布，**不要在其中存放真实密钥**；`uat` / `prod` 的数据库连接串、`SESSION_SECRET` 请用环境变量或 Secret 注入覆盖。
- 配置不支持热加载，修改后需重启服务。

| 变量 | 必填 | 说明 |
|---|---|---|
| `APP_ENV` | 是 | 运行环境 |
| `DATABASE_URL` | 正常模式必填 | PostgreSQL 连接串（应用账号需是**非超级用户**，否则行级安全不生效）。安装模式下由向导生成并保存；若已配置则回填到向导页面 |
| `SESSION_SECRET` | 配置了数据库时必填 | 会话签名密钥，建议 ≥ 32 位随机串，各环境使用不同的值；安装向导未检测到时自动生成并保存 |
| `SETUP_COMPLETED` | 否 | 是否已完成初始化，**唯一决定是否进入安装模式**：`true` 走正常模式（须已配置 `DATABASE_URL` 与 `SESSION_SECRET`），未设置或 `false` 进入安装模式（`/setup` 可进入）。是否配置 `DATABASE_URL` 不影响判定，已配置的连接串与会话密钥会回填到向导页面（密码与密钥只显示脱敏值，原样提交即沿用）。向导完成后自动写入设置文件，不出现在系统设置页；重新初始化前还需清空库内管理员 |
| `SETUP_LOCAL_DATABASE_URL` | 否 | 安装向导「本地数据库」使用的连接串（不返回给浏览器）。**默认即为 compose 内置 PostgreSQL**（`postgres://aione:aione_llm_hub@postgres:5432/aione_llm_hub`），按示例 compose 部署无需设置；改了内置库的账号/库名/密码时 compose 会自动拼好 |
| `SETUP_TOKEN` | 否 | 安装令牌；设置后向导的检测与初始化接口必须携带，公网部署务必设置 |
| `AUTO_MIGRATE` | 否 | 启动时自动执行未应用的迁移，默认 `false`（迁移落后则拒绝启动）；compose 示例默认 `true` |
| `COOKIE_SECURE` | 否 | 会话 Cookie 是否带 Secure 属性；未配置时 `prod` / `uat` 为 `true`，其余为 `false` |
| `HTTP_ADDR` | 否 | 监听地址，默认 `:40001` |
| `DB_MAX_CONNS` | 否 | 连接池上限，默认 10 |
| `LOG_RETENTION_DAYS` | 否 | 请求日志保留天数，默认 30 |
| `AUDIT_RETENTION_DAYS` | 否 | 审计日志保留天数，默认 365，0 表示永久保留 |
| `GLOBAL_DEBUG` | 否 | 全局记录 debug 日志，默认 false；开启后所有调用都记录原始请求/响应，但不在响应中附带 debug 内容（需请求显式传 debug=true） |
| `LOG_QUEUE_SIZE` | 否 | 日志异步队列容量，默认 10000 |
| `MAX_REQUEST_BODY_BYTES` | 否 | 调用入口请求体上限，默认 67108864（64 MiB，需容纳 base64 图片）；反向代理的 `client_max_body_size` 须不小于该值 |
| `SESSION_TTL_HOURS` | 否 | 管理端会话有效期，默认 12 |
| `SWAGGER_ENABLED` | 否 | 是否开放 `/swagger/index.html`，`prod` / `local-prod` 默认关闭 |
| `CORS_ALLOWED_ORIGINS` | 否 | 允许浏览器跨域直接调用 `/v1/*` 网关接口的来源，逗号分隔、精确匹配，如 `https://app.example.com,http://192.168.1.227:8082`；默认不启用。可填 `*` 允许任意来源（网关用 API Key 鉴权且不下发 `Allow-Credentials`，不暴露 Cookie 登录态）；管理端 `/api/*` 不受影响，始终不开放跨域 |
| `WEB_DIST_DIR` | 否 | 前端静态资源目录，镜像内默认 `/app/web`；留空则不托管 |
| `CONFIRM_PROD` | `local-prod` 必填 | 本机连接生产资源时需显式设为 `true` |

### 管理端用户

管理端用户存放在数据库表 `admin_user` 中，不再通过配置文件提供。通过安装向导部署时，超级管理员由向导创建，不会再生成随机密码。以下为**不使用向导**（直接配置 `DATABASE_URL`）时的行为：首次启动且表为空时，服务会自动创建管理员 `admin`，并在**启动日志中输出一次随机初始密码**（`local-dev` 固定为 `admin123`）。请登录后进入「平台管理 → 用户管理」新增用户、修改初始密码。

## 3. 数据库准备

1. 创建数据库与**普通（非超级用户）**应用账号，授予该库的建表与读写权限。
2. 执行迁移（首次部署与每次升级后各执行一次）：

```bash
docker run --rm -e APP_ENV=prod -e DATABASE_URL=... -e SESSION_SECRET=x \
  --entrypoint /app/migrate aione-llm-hub up
```

服务启动时会校验迁移版本，**落后或处于 dirty 状态会拒绝启动**；默认不会自动执行迁移，开启 `AUTO_MIGRATE=true` 后启动时先自动迁移再校验（dirty 仍会拒绝启动）。

通过安装向导部署时无需手工执行迁移。迁移若中途失败会留下 **dirty** 状态，向导与服务都**不会自动强制修复**：请人工排查后用 `migrate` 工具处理；compose 内置库在尚无业务数据时，也可直接删除 `pgdata` 与 `hub-config` 两个卷重新安装。

**既有部署升级（重要）**：现在是否进入安装模式只由 `SETUP_COMPLETED` 决定，未设置视为 `false`。已经在运行、直接配置了 `DATABASE_URL` 的部署，升级前请先设置 `SETUP_COMPLETED=true`，否则服务会进入安装模式、业务接口返回 503。

**从旧版 compose 示例迁移**：旧示例要求设置 `DATABASE_URL`、`SESSION_SECRET` 并手工执行 `migrate` 服务。继续使用原有数据库的，保留这两个环境变量（此时不会出现向导），并删除已不再需要的变量与 `migrate` 服务即可；或改用新示例并在向导里选择「远程数据库」指向原库（向导会因库内已有管理员而拒绝，需用环境变量方式）。
请求日志按日分区，启动时会同步创建今天起的分区，并由后台任务每小时维护（创建未来分区、删除过期分区），无需 `pg_partman`。

## 4. 运行

```bash
docker run -d --name aione-llm-hub -p 40001:40001 \
  -e APP_ENV=prod \
  -e DATABASE_URL='postgres://user:***@db-host:5432/aione_llm_hub?sslmode=disable' \
  -e SESSION_SECRET='<随机串>' \
  aione-llm-hub
```

也可参考 `docker-compose.example.yml`。健康检查：`GET /healthz`。

- 管理后台：`http://<host>:40001/`
- 调用入口：`POST /v1/chat/completions`、`POST /v1/responses`、`GET /v1/models`，鉴权为 `Authorization: Bearer <API Key>`
- 若置于反向代理之后，**务必关闭对 SSE 响应的缓冲**（nginx：`proxy_buffering off;`），并把读超时设得足够长；网关已设置 `X-Accel-Buffering: no`。

## 5. 优雅停机与日志丢失

服务收到 `SIGTERM` 后先停止接收请求，再把日志队列里尚未落库的事件尽力写入（最长 10 秒）。进程被 `kill -9` 或崩溃时，队列内未落库的日志会丢失，这是设计文档中已确认的取舍；可通过监控日志中的“请求日志队列已满”告警观察积压。

## 6. 单实例限制

场景生效版本与虚拟密钥使用进程内缓存（TTL 60 秒，变更时主动失效）。**一期按单实例部署**；多实例时，其他实例最长有 60 秒的不一致窗口，后续可引入版本号轮询或消息通知。
