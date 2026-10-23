## Context

动机见 proposal.md。现状约束：

- `config.Load()` 在启动时用 `godotenv.Load` 读 `env/.env.<APP_ENV>`（不覆盖已存在的进程环境变量），之后把值拷进 `Config` 结构并按值注入各组件：`logger.Init(level)`、`router.Deps.SessionTTL / MaxBodyBytes`、`NewPartitionJob(pm, retentionDays)`、`NewCallLogWorker(..., queueSize)`、`db.NewPool(url, maxConns)`、`http.Server{Addr}`。因此除 `LOG_LEVEL`（本身也只是初始化一次）外，运行期没有任何可变配置。
- 容器镜像 `ENV_DIR=/app/env`，进程以非 root 的 `app` 用户运行，目录默认不可写。
- 管理端只有“登录/未登录”，没有角色；所有管理员账号权限等同。
- 项目为整洁架构：`domain → usecase(port) → adapter/infra`，`cmd/hub/main.go` 为组合根；前端为 TanStack Router + feature 目录，API 类型由 swagger 经 `make gen-client` 生成。

## Goals / Non-Goals

**Goals:**

- 管理端可查看全部环境参数的生效值与来源，并修改允许修改的参数。
- 修改持久化到文件，重启后保持；即时类参数无需重启。
- 不破坏现有部署：不存在覆盖文件时行为不变，`.env` 文件格式不变。

**Non-Goals:**

- 不开放 `ADMIN_ACCOUNTS`（账号/密码哈希）、`APP_ENV`、`ENV_DIR`、`CONFIRM_PROD`、`MIGRATIONS_DIR`、`WEB_DIST_DIR`（部署期路径/身份，改错会导致无法登录或启动）。
- 不做进程内自重启或配置推送到多实例；多实例部署需各自修改（覆盖文件在本地目录）。
- 不把代码中硬编码的常量（Scene/ApiKey 缓存 60s、`lastUsed` 刷新 10s、上游 `defaultTimeout` 60s、`ReadHeaderTimeout` 10s、优雅停机 15s 等）纳入设置，它们不是现有可配置项；如需要另行提案。
- 不做配置修改历史/回滚与细粒度权限。

## Decisions

### 1. 设置项用“静态注册表”描述，一处定义、多处复用

在 `internal/infra/config` 定义 `Setting` 描述表：键、分组、类型（int/bool/enum/string/secret）、默认值、生效方式（`Hot` / `Restart` / `ReadOnly`）、校验函数。`Load()`、查询接口、更新校验全部基于这张表，避免“校验规则在启动和 UI 各写一份”而漂移。

备选：为每个参数手写 handler 字段 → 新增参数要改多处，否决。

### 2. 加载优先级与来源追踪

`Load()` 的顺序：

1. 先快照“进程启动时本来就存在的环境变量键集合”（来源 = 环境变量，锁定）。
2. 读覆盖文件 `<ENV_DIR>/settings.<APP_ENV>.json`，把其中未被环境变量占用的键 `os.Setenv`。
3. 再 `godotenv.Load(.env.<APP_ENV>)`（不覆盖已存在值）。
4. 其余走默认值。

这样复用现有 `getString/getInt32/getBool` 读取路径，优先级自然是 `进程环境变量 > 覆盖文件 > .env > 默认值`；来源由“环境变量快照集合 + 覆盖文件键集合 + .env 是否出现”推出，并随 `Config` 一起保存供查询使用。`.env` 解析改用 `godotenv.Read` 取得键集合再逐键设置，以便区分来源。

备选：直接改写 `.env.<APP_ENV>`。已被用户否决：需要保留注释/格式、与 `$`/引号转义纠缠，且镜像内该目录通常随镜像发布。

### 3. 覆盖文件格式与写入

JSON 对象 `{"LOG_LEVEL":"debug","DB_MAX_CONNS":"20"}`，值统一存字符串，与环境变量语义一致。写入流程：读现有内容 → 合并变更 → 写 `settings.<APP_ENV>.json.tmp`（0600）→ `fsync` → `rename` 覆盖。进程内用互斥锁串行化保存，避免并发保存相互覆盖。目录不可写时返回明确错误，且**先落盘成功再改内存**，保证失败时运行值不变。

文件含 `DATABASE_URL` / `SESSION_SECRET` 明文，因此权限 0600；这些文件应加入 `.gitignore`（`env/settings.*.json`）。

### 4. 运行时可变值：`RuntimeSettings`

新增并发安全的运行时持有者（`atomic` 值 + `slog.LevelVar`），只包含 Hot 类参数：

- `LOG_LEVEL`：`logger.Init` 改为使用 `slog.LevelVar` 并导出，更新时 `Set`。
- `SESSION_TTL_HOURS`：`authHandler.ttl` 改为从 `RuntimeSettings` 取（每次登录时读取）。
- `MAX_REQUEST_BODY_BYTES`：`gatewayHandler.maxBodyBytes` 同样每次请求读取。
- `LOG_RETENTION_DAYS`：`PartitionJob` 的 `retentionDays` 改为 `func() int`，每次执行读取，下一轮（≤1 小时）生效，不额外触发即时清理（避免调小保留期瞬间物理删除分区的惊吓；需要立即清理属于运维动作，不在本次范围）。

Restart 类参数只落盘，不碰运行值。

备选：保存后对全部参数做“尽量热更新”（重建连接池、日志队列、监听地址）。风险高、收益低（用户已选择分级方案），否决。

### 5. 待重启判定：对比“已保存值”与“进程启动时的运行值”

`Config` 在启动时保留一份不可变的“启动快照”。查询时对每个 Restart 类参数比较覆盖文件（合并 `.env` 与默认后的有效值）与启动快照，不同即“待重启生效”。这样不需要额外状态文件，改回原值自动取消标记，重启后自然清零。`SESSION_SECRET` / `DATABASE_URL` 用哈希或直接字符串比较，只输出布尔，不输出值。

### 6. 敏感项处理

`DATABASE_URL`、`SESSION_SECRET` 回显时脱敏，完整明文永不出现在 API 响应里：

- `DATABASE_URL`：用 `net/url` 解析，密码替换为固定 `******`（不泄露长度）；host 保留首尾各 2 字符、中间 `***`，不足 5 字符整体 `***`；端口、用户名、库名、参数保留。解析失败时整串退化为 `****`。
- `SESSION_SECRET`：保留首尾各 2 字符、中间固定 `****`，不足 9 字符整体 `****`。

因为回显值是脱敏的，PUT 的比较规则是：提交值 == 当前脱敏回显 → 视为未改；提交值含占位（`******` 密码、host/密钥含 `***`）但不等于回显 → 400，防止占位文本被当作真实值落盘；其余视为完整新值。因此只想改库名或端口时也必须重新输入完整连接串，这是脱敏回显的固有代价，页面在点击“修改”时给出提示。

日志审计只记键名；待重启对比在后端用明文比较，只输出布尔。

备选：write-only（只返回是否已设置）更安全，但用户明确要求能看到脱敏后的内容以便核对，故采用脱敏回显。

`DATABASE_URL` 保存前做一次真实连通性检查（`pgx` 解析 + 带 5 秒超时的 ping），失败拒绝保存——因为该值只在重启时才会被使用，一旦写入错误值，重启即起不来，且管理端自身也将不可用。`SESSION_SECRET` 要求至少 16 字符（仅对通过设置页修改的值生效，不改变启动时对已有 `.env` 的校验，以免旧环境无法启动）。

### 7. API 与分层

- `GET /api/admin/settings`、`PUT /api/admin/settings`，挂在已有 `/api/admin` 会话组下（不需要 `X-Workspace-Id`，属平台级）。
- `PUT` 请求体：`{"values": {"LOG_LEVEL": "debug", ...}}`，字符串值，服务端按注册表解析；响应与 GET 同结构并带 `restartRequired` 与 `pendingRestart` 键列表。
- 错误码：校验失败 400；环境变量锁定 409；落盘失败 500（apperr 既有约定）。
- 分层：`usecase/port.SettingsStore`（读/写覆盖文件、读取启动快照）；`usecase/admin.SettingsUsecase`（校验、合并、热更新、审计日志）；`infra/config` 提供 `SettingsStore` 实现；`adapter/http/settings.go` 做 DTO 与 swagger 注解；`main.go` 装配。

### 8. 前端

新增路由 `/_authenticated/settings`，侧边栏“平台管理”下加“系统设置”。表单用 react-hook-form + zod（沿用项目现有组件和写法，参考 `features/providers`），按分组渲染，字段旁显示“即时生效 / 需重启”和来源徽标；锁定项与只读项禁用；顶部在 `pendingRestart` 非空时显示告警条。保存只提交被修改的字段。

## Risks / Trade-offs

- [写入错误的 `HTTP_ADDR` 导致重启后无法监听] → 保存前校验地址格式（`net.SplitHostPort` 且端口范围合法）；页面对 Restart 类参数明确提示。
- [写入错误的 `DATABASE_URL` 导致重启失败] → 保存前真实连通性检查；覆盖文件可由运维手工删除/修改恢复，文档说明。
- [修改 `SESSION_SECRET` 重启后所有人被登出] → 页面与响应显式提示；仅在重启时生效，不会立刻踢掉当前会话。
- [覆盖文件含明文密钥] → 0600 权限、加入 `.gitignore`、API 仅脱敏回显；明文落盘是用户选择“保存到配置文件”的固有代价，`.env` 本身同样含明文。
- [容器内目录不可写] → 保存返回明确错误；部署文档要求挂载可写卷或调整属主，这是一项部署变更（见 Migration Plan）。
- [多实例/滚动更新下各实例配置不一致] → 明确列为非目标，仅影响接收到该请求的实例；后续如需要可引入集中配置。
- [即时类参数 `LOG_RETENTION_DAYS` 调小后不立即清理] → 设计如此，页面文案说明“下一轮维护起生效”。
- [任意管理员均可改系统参数] → 现有系统无角色，沿用；已在 proposal 的 Impact 中声明，后续引入角色时收紧。

## Migration Plan

1. 部署新版本：无覆盖文件时一切照旧，无需迁移。
2. 容器环境：让 `ENV_DIR`（默认 `/app/env`）对 `app` 用户可写——Dockerfile 里对该目录 `chown`，或把一个可写卷挂载到该路径（卷会遮盖镜像内自带的 `.env.*` 示例，需把实际 `.env.<APP_ENV>` 一并放入卷）。`docs/deploy.md` 补充说明。
3. 回滚：删除 `settings.<APP_ENV>.json` 即恢复到只由 `.env`/环境变量决定；回退旧版本二进制时该文件会被忽略，不影响启动。
