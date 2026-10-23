## 1. 配置放宽与新增配置项

- [x] 1.1 `config.Load` 去掉 `DATABASE_URL` 必填，新增 `Config.SetupMode`（无连接串即为真）；`SESSION_SECRET` 仅在正常模式必填；验证：`config_test.go` 新增用例——无连接串加载成功且 `SetupMode=true`、有连接串缺密钥失败、有连接串且有密钥为正常模式
- [x] 1.2 新增配置 `SETUP_LOCAL_DATABASE_URL`、`SETUP_TOKEN`、`AUTO_MIGRATE`、`COOKIE_SECURE`（均可选；`COOKIE_SECURE` 未配置时按 `prod/uat` 推导），`LogValue` 脱敏输出；验证：单元测试覆盖默认值、非法布尔值报错、日志中不出现连接串与令牌取值
- [x] 1.3 `config.Store` 增加 `MarkApplied(keys ...string)` 将指定键的「启动时值」更新为当前值；验证：单元测试——`Save` 后未标记时 `Running != Value`，`MarkApplied` 后一致，系统设置列表不再把该键标为待重启
- [x] 1.4 `authHandler` 的 `secure` 改由配置的 `COOKIE_SECURE` 决定（`NewRouter` 的 `Deps` 增加该字段）；验证：HTTP 测试——开启时 Set-Cookie 含 `Secure`，关闭时不含
- [x] 1.5 `cmd/migrate` 在执行前自行校验 `DATABASE_URL` 非空并给出明确提示；验证：不设连接串执行 `migrate version` 得到该提示且退出码非 0

- [x] 1.6 新增隐藏配置项 `SETUP_COMPLETED` 作为唯一的模式开关：`true` 为正常模式（缺连接串/非法值报错），未设置或 `false` 为安装模式，`DATABASE_URL` 不参与判定；向导成功后写入 `true`，且 `DATABASE_URL`/`SETUP_COMPLETED` 被环境变量占用时检测失败；验证：`config_test.go` 已补用例（尚未运行），`go build`/`go vet` 通过
- [x] 1.7 向导页面回填：状态接口返回已配置连接串的地址/端口/用户/库名/SSL 模式与脱敏的密码、会话密钥；原样提交脱敏值沿用真实值（数据库密码要求连接目标未改动）；新增 `sessionSecret` 输入项；验证：`setup_test.go`、`schema.test.ts` 已补用例（尚未运行），`go vet`、`tsc`、`eslint` 通过
- [x] 1.8 已初始化数据库的「清空重来 / 跳过」：检测返回 `existingData`/`migrationDirty`/库名；`Initialize` 校验处理方式并在选择清空时服务端校验库名；清空按 重置→迁移→创建管理员 的顺序，跳过则不创建管理员且 dirty 不可跳过；`Session.Reset` 仅删除当前 schema 内当前账号拥有的对象；前端检测步骤提供选择与库名确认；验证：`setup_test.go`、`check-step.test.tsx` 已补用例（尚未运行），`go vet`、`tsc`、`eslint` 通过。**`Reset` 的 SQL 尚未在真实 PostgreSQL 上验证**

## 2. 数据库层：检测与带进度的迁移

- [ ] 2.1 新增 `db.Probe(ctx, dsn) ProbeResult`：一次性连接（连接 5s、整体 10s 超时），返回连通、数据库是否存在（识别 `3D000`）、版本是否 ≥ 13、`rolsuper`/`rolbypassrls`、当前模式 `CREATE` 权限、`admin_user` 是否存在及行数、迁移表状态；全部为只读查询；验证：用 docker 起 PG 的集成测试（沿用 `eval_integration_test.go` 的方式）覆盖超级用户账号、普通账号有/无建表权限、空库、已迁移且已有管理员、库不存在
- [ ] 2.2 新增 `db.MigrateUpWithProgress(dsn, dir, cb)`：循环 `Steps(1)` 并回调（已应用/总数），dirty 状态直接返回可识别的错误，不做 `Force`；验证：集成测试——空库逐步回调到最新版本；手工制造 dirty 版本时返回 dirty 错误且不修改版本
- [x] 2.3 新增错误脱敏工具：把已知密码值与连接串中的凭据从驱动错误文本中替换；验证：单元测试——含密码的 pgx 连接错误文本脱敏后不含密码

## 3. 组合根拆分与在线切换

- [ ] 3.1 把 `cmd/hub/main.go` 的装配与后台任务启动抽成 `buildApp(ctx, cfg, pool) (*App, error)`，`App` 提供完整路由与 `Stop()`（先停 worker 并等待刷出日志，再关连接池，保持原顺序）；正常模式下启动流程保持等价；验证：`go build ./...` 通过，使用有 `DATABASE_URL` 的配置启动后管理端登录、网关调用与优雅停机行为与改动前一致
- [ ] 3.2 在正常模式启动路径加入 `AUTO_MIGRATE`：开启时在 `CheckMigrated` 前执行 `MigrateUp`，dirty 或迁移失败退出；关闭时行为不变；验证：集成测试——关闭时迁移落后拒绝启动，开启时自动迁移后启动成功
- [x] 3.3 实现可切换 handler：`http.Server.Handler` 固定为读取 `atomic.Pointer` 的分发函数，提供 `Swap`；验证：并发测试——切换期间并发请求不 panic，每个请求只落在旧或新路由之一
- [x] 3.4 `main` 按 `cfg.SetupMode` 分支：安装模式创建安装路由并启动 HTTP；正常模式走原流程；退出时无论哪种模式都正确 `Stop()`；验证：不设任何数据库配置启动，进程正常监听，`/healthz` 返回 200

## 4. 安装后端

- [x] 4.1 新增 `usecase/setup`：状态机（`idle/running/done/failed` 与 `phase`）、互斥与重复提交冲突、`Test`（调用 `db.Probe` 汇总为检查项列表：连接、版本、非超级用户/不绕过 RLS、建对象权限、库状态、配置目录可写）；验证：单元测试（Probe 用假实现）覆盖各检查项通过/失败组合，以及 `running` 时二次提交返回冲突
- [ ] 4.2 `setup.Initialize` 异步执行：重新校验输入与检测 → 建池 → `MigrateUpWithProgress` → 写入超级管理员（`created_by=setup`，沿用用户名与密码校验规则，bcrypt 哈希，唯一冲突按已初始化处理）→ 生成/沿用 `SESSION_SECRET` 并 `Store.Save` + `MarkApplied` → `EnsureRange` 分区 → `buildApp` → `Swap`；任一步失败关闭已建连接池、保持安装模式、状态置 `failed`；验证：集成测试——成功路径后管理员可登录；迁移失败、管理员已存在、配置目录不可写三种失败路径均不切换且可重试
- [x] 4.3 `local` 类型只使用 `SETUP_LOCAL_DATABASE_URL`，忽略请求中的连接字段；未配置该项时选择 `local` 返回 400；验证：HTTP 测试——带伪造 host 的 `local` 请求不会连接伪造地址（用假 Probe 断言入参）
- [x] 4.4 新增 `adapter/http/setup.go`：`GET /api/setup/status`（两种模式都注册）、`POST /api/setup/test-database`、`POST /api/setup/initialize`（仅安装路由注册）；`SETUP_TOKEN` 恒定时间校验（403 且不连库）、按 IP 每分钟 10 次限流、检测全局单并发、响应与日志不含凭据，补充 swag 注解；验证：HTTP 测试覆盖令牌缺失/错误/正确、限流触发、正常模式下这两个写接口返回 404、状态响应不含敏感字段
- [x] 4.5 安装路由：除安装接口与 `/healthz` 外，`/api/admin/*` 与 `/v1/*` 返回 503 + `SETUP_REQUIRED`，其余走前端静态资源回退；启动时未设令牌输出开放警告；验证：HTTP 测试断言 503 的响应体错误码，未设令牌时日志含警告
- [ ] 4.6 重新生成 swagger 文档与前端 API 类型（`make` 对应目标 / `pnpm gen:api`）；验证：生成产物包含新增的三个接口，前端 `pnpm build` 类型检查通过

## 5. 前端向导

- [x] 5.1 `api/client.ts` 增加 setup 相关接口与类型；在 axios 统一拦截 `503 + SETUP_REQUIRED` 跳转 `/setup`，并抑制「登录已过期」与错误 toast；验证：组件/单元测试——收到该错误码时导航到 `/setup` 且不弹出登录过期提示
- [x] 5.2 根路由 `beforeLoad` 拉取安装状态：未初始化且目标非 `/setup` 跳 `/setup`，已初始化且目标为 `/setup` 跳 `/sign-in`；验证：路由测试覆盖两种重定向与「已初始化访问登录页不受影响」
- [x] 5.3 新增 `/setup` 路由与向导组件（不在 `_authenticated` 下）：第一步管理员（用户名、密码、确认密码，规则与用户管理一致）与数据库类型（本地/远程；本地不可用时置灰并说明；远程字段含 SSL 模式；配置了令牌时先输入令牌）；验证：组件测试覆盖校验提示、本地/远程字段切换、本地不可用置灰
- [x] 5.4 「下一步」触发数据库检测并逐项展示结果（通过/失败/警告与说明），存在失败项时停留并允许修改重试；验证：组件测试用模拟接口覆盖全部通过、单项失败、限流提示
- [x] 5.5 初始化步骤：提交后轮询状态（1s），展示阶段与迁移进度，失败显示脱敏原因并可返回修改；完成页显示「初始化完成」与「进入首页」按钮；验证：组件测试覆盖进度推进、失败重试、完成跳转 `/`
- [ ] 5.6 凭据不落浏览器存储：向导状态仅存组件内存，不使用持久化 store/`localStorage`/`sessionStorage`；验证：测试中完成整个流程后断言存储为空；`pnpm lint` 与 `pnpm build` 通过

## 6. 部署

- [ ] 6.1 新增 PostgreSQL 初始化脚本（如 `deploy/postgres/init/01-app-role.sh`）：创建 `LOGIN NOSUPERUSER NOBYPASSRLS` 的应用账号并创建由其拥有的业务库，账号/库名/密码取自环境变量并用 psql 变量安全引用；验证：对空数据卷启动后 `\du` 显示账号无 Superuser/Bypass RLS，库属主正确；密码含单引号与 `$` 时仍成功
- [ ] 6.2 重写 `docker-compose.example.yml`：`postgres:16-alpine`（健康检查、`pgdata` 卷、不映射端口、变量默认值）、`hub`（`depends_on` 健康、`hub-config` 卷挂 `ENV_DIR`、`SETUP_LOCAL_DATABASE_URL`、`APP_ENV=prod`、`AUTO_MIGRATE=true`、`COOKIE_SECURE=false` 及 HTTPS 提示注释），移除 `DATABASE_URL`/`SESSION_SECRET`/`ADMIN_ACCOUNTS` 必填与手工 `migrate` 服务；验证：无 `.env` 文件执行 `docker compose up -d` 两个服务均 healthy，浏览器访问进入向导且本地数据库选项可选
- [ ] 6.3 确认 `hub-config` 卷对运行用户 `app` 可写（必要时调整 `Dockerfile` 目录属主并更新注释）；验证：向导完成后卷内存在权限 0600 的 `settings.prod.json`，重建 `hub` 容器后直接进入登录页
- [ ] 6.4 去掉 `apps/server/env/.env.prod` 与 `.env.uat` 中的占位 `DATABASE_URL` 和固定 `SESSION_SECRET`（保留其余项与注释）；验证：构建镜像后用这两个环境启动、不带连接串进入安装模式；`git grep` 确认仓库中不再存在该固定密钥
- [ ] 6.5 更新 `docs/deploy.md` 与 `Dockerfile` 头部注释：首次安装流程、`SETUP_LOCAL_DATABASE_URL`/`SETUP_TOKEN`/`AUTO_MIGRATE`/`COOKIE_SECURE` 说明、公网部署必须设置令牌、数据库密码修改对已有卷不生效、dirty 迁移与丢失配置卷的人工处理、旧 compose 的迁移方式；验证：按文档从零操作一遍能够完成部署

## 7. 整体验证

- [ ] 7.1 端到端（本地数据库）：全新 compose → 打开页面被引导到 `/setup` → 设置管理员并选本地数据库 → 检测通过 → 初始化进度走完 → 完成 → 进入首页并用该账号登录；验证：全流程成功，之后访问 `/setup` 被重定向到登录页，对 `POST /api/setup/initialize` 返回 404
- [ ] 7.2 端到端（远程数据库）：分别用超级用户账号、无建表权限账号、已有管理员的库、错误密码、不存在的库验证检测阶段均给出对应失败项并阻止继续；用合规账号可完成初始化；验证：每种情形的页面提示与 spec 场景一致
- [ ] 7.3 重启与兼容：向导完成后重启 `hub` 仍为正常模式；停止数据库后重启 `hub` 不出现向导；既有 `DATABASE_URL` 配置的部署升级后行为不变（含首次启动随机管理员密码日志）；验证：三种情形逐一通过
- [ ] 7.4 升级自动迁移：在已安装的 compose 上换入带新迁移的镜像重建 `hub`，验证自动迁移后可用；`AUTO_MIGRATE` 关闭时迁移落后拒绝启动并提示
- [ ] 7.5 `go vet ./...`、`go test ./...`（含集成）、`pnpm lint`、`pnpm build`、`pnpm test` 全部通过；`openspec-cn validate add-first-run-setup-wizard --strict` 通过
