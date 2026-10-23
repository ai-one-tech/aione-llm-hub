## Context

动机与范围见 proposal.md；行为契约见 `specs/`。以下只记录影响方案的现状约束：

- **组合根**：`apps/server/cmd/hub/main.go` 的 `run()` 在一个函数里依次做：加载配置 → `CheckMigrated` → `NewPool` → 创建管理员 → 装配全部 repository/usecase → 启动后台 worker（日志分区、日志落库、评测调度、API Key 最近使用）→ 创建 `http.Server`。所有依赖都持有同一个 `*pgxpool.Pool`，没有「数据库晚到」的概念。
- **配置**：`config.Load()` 强制 `DATABASE_URL`、`SESSION_SECRET`；`Store` 已支持「环境变量 > `settings.<APP_ENV>.json` > `.env.<APP_ENV>` > 默认值」并能原子写覆盖文件（0600），`DATABASE_URL` / `SESSION_SECRET` 都是 `restart` 类参数，页面上通过「启动时值 vs 当前值」判定是否待重启。
- **迁移**：`golang-migrate`（pgx5 驱动），服务启动只校验版本不自动迁移；`cmd/migrate` 为独立二进制。迁移里有 RLS 策略、PL/pgSQL 函数、触发器和分区表，要求执行账号是**非超级用户**（否则 RLS 被绕过），且是所建表的拥有者（`FORCE ROW LEVEL SECURITY`）。
- **认证**：管理员存于 `admin_user` 表；会话 Cookie 由 `SESSION_SECRET` 签名，`Secure` 属性硬编码为 `env == prod || uat`。
- **前端**：TanStack Router 文件路由，`_authenticated` 布局的 `beforeLoad` 通过 `/auth/me` 判断登录态；登录页在 `(auth)/sign-in`；API 类型由 `gen:api` 从 swagger 生成。
- **随镜像发布的 `.env.prod` / `.env.uat`** 含占位 `DATABASE_URL` 和一个已入库的固定 `SESSION_SECRET`，与「无数据库配置即安装模式」的判定冲突，也是安全隐患。

## Goals / Non-Goals

**Goals:**

- 服务可在零数据库配置下启动，通过向导完成配置、迁移、初始化并**在进程内**切换为正常模式。
- 向导对数据库的检测要能提前拦截会导致 RLS 失效或迁移半途失败的情况。
- 既有部署（已提供 `DATABASE_URL`）零行为变化。
- compose 默认即可用，数据库账号、库、权限、持久化、健康检查都由 compose 搞定。

**Non-Goals:**

- 不做多实例/多副本下的安装协调：安装模式只支持单实例。
- 不在应用内下载或嵌入 PostgreSQL（compose 内置 PG 容器即可，见此前讨论）。
- 不做 SQLite 或其他数据库支持。
- 不做「导入已有数据库并接管管理员」的恢复向导：目标库已有管理员一律拒绝，改用环境变量配置。
- 不自动修复 dirty 迁移、不自动创建目标数据库。
- 不创建默认工作空间或示例数据；不做向导完成后的自动登录。

## Decisions

### D1：模式仅由 `SETUP_COMPLETED` 决定（默认 false），`DATABASE_URL` 只用于页面回填，均不探测数据库状态

`SETUP_COMPLETED=true` → 正常模式（须有连接串）；未设置或 `false` → 安装模式。是否配置了 `DATABASE_URL` 不参与判定。

- 备选 A：启动时连库，库里没有管理员就进安装模式。**否决**：已初始化系统在数据库抖动时会重新开放向导，匿名用户可以接管，风险不可接受。
- 备选 B：按是否有连接串推断。**否决（按需求改为显式开关）**：「重新初始化」只能靠删除连接串，且本地开发环境的 `.env` 带连接串时永远看不到向导。
- 代价（**BREAKING**）：既有部署升级后必须显式设置 `SETUP_COMPLETED=true`，否则会进入安装模式、业务接口返回 `SETUP_REQUIRED`。已写入文档与规格；通过向导安装的部署由向导自动写入 `true`，不受影响。
- 开关存放在现有覆盖文件 `settings.<APP_ENV>.json`（也可写在环境变量或 `.env`），登记为**隐藏**设置项：不出现在系统设置页、管理端无法修改，服务内部可读写。
- 向导要保存 `DATABASE_URL`、`SESSION_SECRET`（变更时）与 `SETUP_COMPLETED`；`DATABASE_URL`/`SETUP_COMPLETED` 被进程环境变量占用时无法保存（重启后会再次进入安装模式），因此在检测阶段就判为失败并提示移除环境变量。
- 开关为 `false` 只是开放向导，**不绕过**「目标库已有管理员则拒绝」的检查；重新初始化前仍需清空管理员。
- 回填：已配置的连接串解析出地址、端口、用户、库名、SSL 模式明文回填；`SESSION_SECRET` 与数据库密码**只回填脱敏值**（状态接口无需登录，回填明文等于向任何访问者公开签名密钥/密码）。服务端见到原样提交的脱敏值就沿用真实值，沿用数据库密码时要求连接目标未改动，防止旧密码被发往用户新填的主机；与系统设置页处理敏感项的方式一致。

### D11：已初始化数据库的「清空重来 / 跳过」

- 检测发现已有管理员（或迁移 dirty）时，返回 `existingData`（及 `migrationDirty`、库名）而不是失败，由用户选择：
  - **跳过**：保留数据与管理员，不创建向导里填的管理员，仍执行 `Up`（否则服务因迁移落后无法启动），再持久化并切换；dirty 时禁用。
  - **清空**：`Reset` → `Up` → 创建管理员。清空用一段 PL/pgSQL 只删**当前 schema 内、属主为当前账号**的表（含分区表）、视图、物化视图、函数/存储过程、序列、枚举类型，并排除扩展自带对象。
- 备选：`DROP OWNED BY CURRENT_USER`。**否决**：它会撤销该账号被显式授予的权限（例如 `GRANT CREATE ON SCHEMA public`），清空后迁移可能因权限不足失败，且会波及其他 schema。
- 备选：`DROP SCHEMA public CASCADE`。**否决**：需要 schema 属主权限，普通应用账号通常不具备，且会破坏扩展与其他对象。
- 备选：回退全部 `down` 迁移。**否决**：dirty 状态下无法运行，且 `down` 脚本质量不受保证。
- 二次确认：不可恢复，页面要求输入库名；服务端在 `Initialize` 入口独立校验（库名取自连接串，不信任前端），不通过直接 400，不触达数据库。「跳过」时 `AdminUsername/Password` 仍被校验但不使用。
- 风险：若同一账号在同一 schema 下还拥有**本应用以外**的对象（共用库/共用账号），它们也会被清空。因此确认文案明确写出「当前账号拥有的全部表与数据」，建议为本应用使用独立库与账号。

### D2：可切换的 handler + 组合根拆分，进程内热切换

- 把 `main.run()` 拆成：`bootstrap`（配置、日志）→ 模式分支。正常模式走原流程，抽成 `buildApp(ctx, cfg, pool) (*App, error)`，返回完整路由与 `Stop()`（停 worker 并等待、关闭连接池，保持现有的先刷日志再关池顺序）。
- `http.Server` 的 Handler 固定为一个分发函数，内部读取 `atomic.Pointer[http.Handler]`。安装模式指向「安装路由」，激活后原子替换为 `buildApp` 产出的完整路由；已在途的请求在旧路由上自然结束。
- 备选 A：初始化完成后让进程退出，依赖 `restart: unless-stopped` 重启。**否决**：需求明确要求在线重建连接池；依赖外部重启使非 Docker 部署（裸机、systemd 之外）不可用，且用户看到的是一次断连。
- 备选 B：路由里每个 handler 懒取依赖。**否决**：侵入全部 handler，且无法保证「要么全旧要么全新」。
- 安装路由只含：`/healthz`、`/api/setup/*`、其余 `/api/admin/*` 与 `/v1/*` 返回 503 + `SETUP_REQUIRED`、前端静态资源回退（复用 `serveWeb`）。完整路由里 `GET /api/setup/status` 恒返回已初始化，**不注册**测试与初始化接口——「锁定」靠路由不存在，而不是靠运行时判断。

### D3：安装状态机与异步初始化

- `setup.Usecase` 持有状态：`idle → running(phase) → done | failed(phase, message)`，由互斥保护；`running` 时再次提交返回 409；`failed` 回到可重试状态；`done` 后路由被替换，状态由完整路由的恒真应答取代。
- `phase` 取值：`validating → connecting → migrating → seeding → persisting → activating`。迁移阶段改为循环 `Steps(1)` 并回调，以便展示 `已应用 n / 共 N`。
- 前端用 `GET /api/setup/status` 轮询（1s）。选择异步而非一个长请求：迁移可能耗时数秒到数十秒，反向代理的读超时、浏览器断连都不应影响初始化结果。
- `initialize` 请求体带全部输入并**服务端重新执行与测试接口相同的检测**，密码不在服务端暂存，因此检测与初始化之间没有可被篡改的服务端状态。

### D4：数据库检测项（均为只读查询）

连接使用一次性 `pgx.Connect`（5s 连接超时、整体 10s 超时），不污染连接池。检测项与依据：

| 项 | 判定 |
|---|---|
| 连通与认证 | `Connect` + `Ping` 成功；连上即说明库存在，库不存在由驱动错误码（`3D000`）映射为「数据库不存在」 |
| 版本 | `current_setting('server_version_num')::int >= 130000`（与部署文档「>12」一致） |
| 非超级用户且不绕过 RLS | `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`，任一为真则失败 |
| 建对象权限 | `has_schema_privilege(current_user, current_schema(), 'CREATE')`；失败时报告缺失权限 |
| 目标库状态 | `to_regclass('admin_user')` 存在且行数 > 0 → 「已初始化」，不判失败而是要求用户选择清空重来/跳过（见 D11）；迁移 dirty 只能清空；其余（空库、已迁移无管理员）通过，已迁移时给出「将复用现有结构」的提示 |
| 配置可持久化 | 在配置目录尝试创建并删除临时文件 |

「权限足够」选择用权限函数探测而不是真去 `CREATE TABLE` 试探：避免在用户库里留下痕迹或需要回滚事务的副作用。迁移需要的其余能力（建函数、触发器、策略、分区）都是「模式内建对象 + 对象拥有者」能力的子集，`CREATE` on schema 加上「对象由该账号创建因此拥有」已覆盖。

- 非超级用户设为**硬失败**而非警告：这是部署文档里已声明的 RLS 前置条件，警告会让多租户隔离静默失效。

### D5：配置持久化与「已生效」标记

- 复用 `Store.Save` 写 `DATABASE_URL`；`SESSION_SECRET` 沿用已有值，否则用 `crypto/rand` 生成。
- `Store` 增加 `MarkApplied(keys...)`，把这些键的「启动时值」更新为当前值，系统设置页就不会把它们显示为待重启。
- 顺序固定为：迁移 → 写管理员 → **持久化** → 激活。持久化失败会让「库已有管理员但配置没写下来」，重启后向导又会因「已初始化」拒绝；所以在检测阶段就验证配置目录可写（D4 最后一项），把这个窗口压到近乎不可能，并在失败时提示用环境变量 `DATABASE_URL` 接管。
- 备选：先持久化再迁移。**否决**：迁移失败时配置已落盘，重启会按正常模式因迁移落后拒绝启动，且无法再进向导。

### D6：「本地数据库」靠部署注入的连接串，浏览器永远看不到

- 新增配置 `SETUP_LOCAL_DATABASE_URL`（仅安装模式使用）。存在则状态接口报告 `localDatabaseAvailable=true`，选择 `local` 时服务端用它，**忽略请求中的任何连接字段**。
- 这同时消除了 `local` 路径的 SSRF 面：目标地址完全由部署方决定。`remote` 路径则不可避免地由用户输入决定目标，见 D7。
- 备选：向导里「本地数据库」默认填充 `postgres:5432` 等值让用户确认。**否决**：把容器内部拓扑和默认密码泄露给浏览器，并且仍需输入密码，达不到「零配置」。

### D7：安装窗口的安全控制

安装接口天然无需登录，且 `remote` 检测会让服务端去连接任意地址。控制措施叠加使用：

1. **窗口一次性**：D2 的路由级锁定；
2. **可选 `SETUP_TOKEN`**：设置后测试与初始化必须带令牌（恒定时间比较），向导首步输入；未设置时启动日志输出显著警告。默认**不强制**令牌，是为了守住「`docker compose up -d` 后直接打开浏览器」的体验；对暴露在公网的部署，文档要求设置令牌或先限制访问来源；
3. **限流与并发**：检测接口按客户端 IP 每分钟最多 10 次、全局同时只允许 1 个检测在执行，避免被当作端口扫描器；
4. **脱敏**：驱动错误与响应均不含密码，复用 `mask` 包思路对已知密码值做替换；日志不记录请求体。

- 备选：安装模式默认生成一次性令牌打印到日志（类似 Jenkins）。更安全但与「简化门槛」目标冲突，作为文档推荐做法而非默认。

### D8：compose 与内置 PostgreSQL

- 新增 `postgres:16-alpine`（固定主版本，满足 >12 与分区/RLS）。超级用户仅用于容器内初始化；**应用账号由 `/docker-entrypoint-initdb.d/` 下的脚本创建**：`LOGIN NOSUPERUSER NOBYPASSRLS`，并 `CREATE DATABASE ... OWNER` 该账号。账号、库名、密码来自 `APP_DB_USER` / `APP_DB_NAME` / `APP_DB_PASSWORD`（均有默认值），脚本用 psql 变量引用传值（`:'var'`、`%I`/`%L`），避免密码中的特殊字符导致注入或失败。
- 初始化脚本只在**数据目录为空时**执行一次：改密码对已有卷不生效，文档里明确说明。
- `hub` 通过 `depends_on.condition: service_healthy` 等待数据库；数据库不映射宿主机端口；两个命名卷：`pgdata`（数据库）、`hub-config`（挂到应用的配置目录，保存 `settings.<APP_ENV>.json`）。
- 配置卷挂在 `ENV_DIR`（`/app/env`）：命名卷首次挂载会把镜像内该目录内容复制进去，所以镜像内的 `.env.<APP_ENV>` 仍可用；缺点是之后镜像里 `.env` 的更新不会覆盖卷里的旧副本。由于 `.env.prod` 去掉了易变的敏感值、其余项均有代码默认值，这一点可以接受。
- 默认 `APP_ENV=prod`、`AUTO_MIGRATE=true`、`COOKIE_SECURE=false`（纯 HTTP 可登录；文件注释说明启用 HTTPS 后改为 `true`）。移除失效的 `ADMIN_ACCOUNTS`、`DATABASE_URL`、`SESSION_SECRET` 必填，以及手工 `migrate` 服务。
- 备选：把应用账号直接用 `POSTGRES_USER`。**否决**：官方镜像里 `POSTGRES_USER` 是超级用户，RLS 会被绕过。

### D9：`AUTO_MIGRATE` 与 `COOKIE_SECURE`

- 通过向导安装的用户不会碰命令行，升级后若迁移落后服务拒绝启动就是死胡同，所以补充 `AUTO_MIGRATE`（默认关，保持既有部署行为；compose 默认开）。开启时在 `CheckMigrated` 之前执行 `MigrateUp`，dirty 仍失败退出。
- 当前 `Secure` 属性硬编码为 `prod/uat`，compose 默认走 `prod` 又是纯 HTTP，登录 Cookie 会被浏览器丢弃（`localhost` 除外），「零配置可用」会直接失败。因此增加 `COOKIE_SECURE` 覆盖项；不改变默认推导。

### D10：前端

- 新增不在 `_authenticated` 下的 `/setup` 路由，多步骤组件（管理员与数据库 → 检测结果 → 初始化进度 → 完成），步骤状态只保存在组件内存里，**不使用持久化 store 或浏览器存储**。
- 根路由 `beforeLoad` 拉取 `GET /api/setup/status`（短缓存）：未初始化且目标不是 `/setup` → 跳 `/setup`；已初始化且目标是 `/setup` → 跳 `/sign-in`。
- axios 统一拦截 `503 + SETUP_REQUIRED`：跳 `/setup`，并抑制现有的「登录已过期」提示与错误 toast。
- 轮询只在初始化阶段进行；完成页「进入首页」跳转 `/`，由现有守卫导向登录页。

## Risks / Trade-offs

- [安装窗口被抢占：暴露在公网的新部署被他人先完成安装] → 路由一次性锁定 + 可选 `SETUP_TOKEN` + 启动警告 + 文档要求公网部署必须先设令牌；`remote` 检测的限流与超时。
- [`remote` 检测被当作 SSRF/端口探测] → 仅安装窗口内可用；令牌可选；限流 + 单并发 + 短超时；错误信息只返回分类后的结果而不是原始响应；`local` 路径不接受用户地址。
- [迁移半途失败留下 dirty 版本，重试被 `ErrDirty` 阻止] → 不自动强制修复（风险大于收益）；明确提示并在文档给出人工处理（compose 场景可删除数据卷重来）。迁移多为单文件多语句，非事务执行，该风险真实存在。
- [数据库已有数据但设置文件丢失（例如丢了配置卷）] → 回到安装模式，但检测会因「已存在管理员」拒绝，不会覆盖数据；文档说明用环境变量 `DATABASE_URL` 接管。
- [切换时序：新路由装配完成前来的请求] → 切换用单次原子替换，装配失败则不替换且保持安装模式；在途请求在原路由结束。
- [后台 worker 在切换后才启动，错过启动时的同步分区创建] → 激活流程沿用启动时的顺序：先同步 `EnsureRange` 再启动 worker，任一步失败视为初始化失败并清理已建连接池。
- [组合根拆分的回归风险] → 拆分只做搬运，不改装配顺序与关闭顺序；正常模式启动路径保持逐行等价，由现有集成/启动测试与新增的两种模式启动测试覆盖。
- [compose 默认密码是已知值] → 数据库不映射端口，仅 compose 内部网络可达；文档与文件注释提示首次启动前覆盖；这是对「零配置」的有意取舍。
- [单实例假设] → 多副本时各实例各自处于安装模式、状态不共享；文档注明安装阶段只运行一个实例。

## Migration Plan

1. 先合入配置放宽、组合根拆分、`AUTO_MIGRATE` / `COOKIE_SECURE`（对有 `DATABASE_URL` 的现有部署无行为变化）。
2. 合入安装后端与前端向导，再更新 compose、初始化脚本、文档与镜像随附的 `.env.prod` / `.env.uat`。
3. 既有部署升级：保持原环境变量即可，无需任何操作；使用旧版 compose 示例的用户按新示例迁移（保留原数据库的，继续用 `DATABASE_URL` 环境变量并去掉 `ADMIN_ACCOUNTS`）。
4. 回滚：回退镜像即可；向导写入的 `settings.<APP_ENV>.json` 不影响旧版本（旧版同样读取该文件）；数据库结构无变化。
