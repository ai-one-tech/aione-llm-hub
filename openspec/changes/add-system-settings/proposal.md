## Why

系统的运行参数目前全部靠手工编辑 `env/.env.<APP_ENV>` 或注入进程环境变量，修改后必须登录服务器、改文件、重启进程，且没有任何地方能看到“当前生效值”和“哪些参数改了还没生效”。运维与管理员需要在管理端直接查看并调整这些参数，并把结果持久化，避免每次调整都依赖部署操作。

## What Changes

当前系统可配置的参数（均来自 `config.Load()`，除 `LOG_LEVEL` 外启动后不可变）：

| 参数 | 默认值 | 类别 | 本次处理 |
| --- | --- | --- | --- |
| `LOG_LEVEL` | info | 日志 | 可改，**即时生效** |
| `LOG_RETENTION_DAYS` | 30 | 日志 | 可改，**即时生效**（下一轮分区维护起算） |
| `SESSION_TTL_HOURS` | 12 | 会话 | 可改，**即时生效**（仅影响之后新签发的会话） |
| `MAX_REQUEST_BODY_BYTES` | 1048576 | 网关 | 可改，**即时生效** |
| `LOG_QUEUE_SIZE` | 10000 | 日志 | 可改，**需重启** |
| `DB_MAX_CONNS` | 10 | 数据库 | 可改，**需重启** |
| `HTTP_ADDR` | :40001 | 服务 | 可改，**需重启** |
| `SWAGGER_ENABLED` | 非生产类环境 true | 服务 | 可改，**需重启** |
| `DATABASE_URL` | 无（必填） | 数据库 | 可改（敏感，回显时脱敏：密码与服务器地址中间部分打码），**需重启** |
| `SESSION_SECRET` | 无（必填） | 会话 | 可改（敏感，回显时中间部分打码），**需重启**；生效后所有现有会话失效 |
| `APP_ENV`、`ENV_DIR`、`CONFIRM_PROD`、`MIGRATIONS_DIR`、`WEB_DIST_DIR`、`ADMIN_ACCOUNTS` | — | 部署/账号 | **只读展示**（`ADMIN_ACCOUNTS` 仅显示账号数量，不展示哈希） |

变更内容：

- 新增“系统设置”管理页面（平台管理分组下），按分组展示上述参数、当前生效值、来源（默认值 / 配置文件 / 环境变量）、生效方式（即时 / 需重启），支持编辑保存。
- 新增管理端 API：读取全部设置、批量更新设置。
- 保存时写入独立覆盖文件 `<ENV_DIR>/settings.<APP_ENV>.json`（原子写入），不改动原 `.env.<APP_ENV>`；启动时按 `进程环境变量 > 覆盖文件 > .env.<APP_ENV> > 默认值` 加载。
- 即时生效类参数在保存后热更新，无需重启；需重启类参数保存后页面标记“待重启生效”并列出待生效项。
- 被进程环境变量锁定的参数在页面上只读并说明原因，后端拒绝修改。
- 日志级别、会话 TTL、请求体上限、日志保留天数改为运行时可变（原为启动时固化的值）。

## Capabilities

### New Capabilities

- `system-settings`: 系统运行参数的查看、校验、持久化（覆盖文件）、即时生效/待重启分级，以及对应的管理页面行为。

### Modified Capabilities

<!-- 无：现有 specs 的需求不变；`openspec/specs/` 目前为空，既有行为仅记录在进行中的 add-llm-hub-phase1 变更里。 -->

## Impact

- 后端（`apps/server`）：`internal/infra/config`（加载优先级、覆盖文件读写）、`internal/infra/logger`（可变日志级别）、`internal/infra/worker/partition.go`（保留天数动态读取）、`internal/adapter/http`（新增 settings handler；会话 TTL、请求体上限改为动态读取；`router.go` 注册路由）、`internal/usecase/admin`（新增 settings usecase）、`cmd/hub/main.go`（装配）、swagger 文档重新生成（`make swag`）。
- 前端（`apps/web`）：新增 `features/settings` 与路由 `/settings`，侧边栏新增入口，重新生成 API 客户端类型（`make gen-client`）。
- 部署：容器镜像内 `/app/env` 默认为 root 所有而进程以 `app` 用户运行，需要让 `ENV_DIR` 可写（卷挂载或 chown），并更新 `docs/deploy.md`。
- 无数据库迁移，无新增第三方依赖，现有 API 与 `.env` 文件格式向后兼容（无覆盖文件时行为与现在完全一致）。
- 安全：所有已登录管理员均可访问（现有系统没有角色区分）；敏感值通过 API 仅以脱敏形式回显（密码、服务器地址和密钥的中间部分打码），完整明文不会返回，也不会写入日志。
