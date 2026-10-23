## Why

当前服务启动时强制要求 `DATABASE_URL` 与 `SESSION_SECRET`，并且数据库迁移必须在启动前手动执行（`make migrate-up` / `docker compose run --rm migrate`），迁移落后会直接拒绝启动。首次部署需要用户自己准备 PostgreSQL、非超级用户账号、迁移命令和 `ADMIN_ACCOUNTS` 等配置，门槛高，且仓库随镜像发布的 `.env.prod` / `.env.uat` 还带着占位数据库地址和一个固定的 `SESSION_SECRET`。

目标是让用户 `docker compose up -d` 之后打开浏览器，通过一个首次安装向导完成「管理员账号 + 数据库」的配置、迁移与初始化，全程无需改配置文件或执行命令行。

## What Changes

- **启动不再强依赖数据库**：未配置数据库（且尚未完成安装）时，服务以「安装模式」启动，只提供健康检查、安装向导接口和前端静态资源；业务接口（`/api/admin/*`、`/v1/*`）返回 503 并带 `SETUP_REQUIRED` 错误码。
- **首次安装向导（`/setup`）**：
  1. 设置超级管理员账号、密码，选择数据库类型：**本地数据库**（随 docker-compose 启动的 PostgreSQL）或**远程数据库**（地址、端口、用户、密码、库名）；
  2. 点击「下一步」时先测试数据库：连通性、版本、库是否存在、账号权限是否足够（非超级用户、可建表/函数/策略等）；
  3. 测试通过后在线重新初始化数据库连接池，执行迁移并写入初始数据（超级管理员），并展示进度；
  4. 提示初始化完成，点击进入首页。
- **一次性与锁定**：初始化完成后安装向导永久失效（后端安装写接口不再注册，前端 `/setup` 重定向到登录页）；不会因为数据库临时不可用而重新开放。
- **在线切换为正常模式**：初始化成功后不重启进程，在进程内完成连接池、各用例、后台任务与完整路由的装配并切换。
- **配置持久化**：向导产生的 `DATABASE_URL`、`SESSION_SECRET`（未提供时自动生成）写入现有的 `settings.<APP_ENV>.json` 覆盖文件。
- **docker-compose 简化**：新增 PostgreSQL 服务（非超级用户应用账号与数据库由初始化脚本自动创建、带默认值、不对外暴露端口、数据卷持久化、healthcheck），`hub` 依赖其健康；移除已过时的 `ADMIN_ACCOUNTS` 必填项与手工迁移步骤；挂载配置卷保存向导结果。
- 新增两个可选配置：`AUTO_MIGRATE`（正常模式启动时自动迁移，默认关，compose 默认开，让向导用户升级镜像后无需命令行）与 `COOKIE_SECURE`（显式控制会话 Cookie 的 Secure 属性，使默认纯 HTTP 的 compose 部署可登录）。
- 去掉镜像随附 `.env.prod` / `.env.uat` 中的占位 `DATABASE_URL` 与固定 `SESSION_SECRET`，避免公开的固定密钥。
- **模式由 `SETUP_COMPLETED` 控制**：新增隐藏配置项 `SETUP_COMPLETED`，未设置或 `false` 为安装模式、`true` 为正常模式；是否配置 `DATABASE_URL` 不参与判定，已配置的 `DATABASE_URL`、`SESSION_SECRET` 仅用于向导页面回填（密码与密钥只回填脱敏值）。
- **BREAKING**：既有部署（已配置 `DATABASE_URL`、不使用向导）升级后需设置 `SETUP_COMPLETED=true`，否则会进入安装模式。
- **BREAKING**：`docker-compose.example.yml` 的变量约定变化（不再要求 `DATABASE_URL`、`ADMIN_ACCOUNTS`；新增 PostgreSQL 服务）；使用旧 compose 文件的用户需要按 `docs/deploy.md` 更新。

## Capabilities

### New Capabilities

- `optional-database-startup`: 服务在无数据库配置时的启动行为（安装模式）、模式判定规则、安装模式下的路由与错误约定，以及完成安装后在进程内切换为正常模式。
- `first-run-setup`: 首次安装向导的后端接口与前端流程：状态查询、数据库连通性与权限检测、异步初始化（连接池、迁移、写入超级管理员、持久化配置）、一次性锁定与安全约束。
- `compose-deployment`: docker-compose 一键部署：内置 PostgreSQL、自动创建的非超级用户账号与数据库、默认值、卷与健康检查、配置持久化，以及与安装向导「本地数据库」选项的对接约定。

### Modified Capabilities

<!-- `openspec/specs/` 目前为空（既有能力尚未归档为主 spec），本变更不修改已有主 spec。 -->

## Impact

- **后端（`apps/server`）**：
  - `cmd/hub/main.go`：组合根拆分为「基础设施 + 装配 `buildApp`」，增加可切换的 handler，支持安装模式与在线激活；
  - `internal/infra/config`：`DATABASE_URL` / `SESSION_SECRET` 不再是必填；新增 `SETUP_LOCAL_DATABASE_URL`（本地数据库选项）、`SETUP_TOKEN`（可选）、`COOKIE_SECURE`（可选）等配置；`Store` 需支持将新写入的值标记为「已生效」；
  - `internal/infra/db`：新增数据库权限/版本检测、迁移进度回调；
  - `internal/usecase/setup`（新增）、`internal/adapter/http/setup.go`（新增）、`router.go` 增加安装模式路由；
  - `cmd/migrate` 自行校验 `DATABASE_URL`。
- **前端（`apps/web`）**：新增 `/setup` 路由与多步骤向导页面、根路由安装状态守卫、对 `SETUP_REQUIRED` 的统一处理；重新生成 API 类型（`gen:api`）。
- **部署**：`docker-compose.example.yml`、新增 PostgreSQL 初始化脚本、`Dockerfile` 注释、`docs/deploy.md`、`apps/server/env/.env.prod` 与 `.env.uat`。
- **API**：新增 `GET /api/setup/status`、`POST /api/setup/test-database`、`POST /api/setup/initialize`（均无需会话）；其余 API 契约不变。
- **安全**：向导回填不向浏览器返回密码与会话密钥明文；安装窗口内接口无需登录，且「测试数据库」会由服务端发起对任意地址的连接（有 SSRF/端口探测面）；通过一次性窗口、可选 `SETUP_TOKEN`、串行化与超时限制控制，详见 design。
- **数据/迁移**：不新增迁移；不改变现有表结构。
