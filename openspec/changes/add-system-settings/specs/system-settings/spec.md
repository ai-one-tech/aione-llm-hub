## Purpose

让已登录的管理员在管理端查看并动态修改系统运行参数，修改结果持久化到配置文件；可即时生效的参数无需重启，其余参数明确标记为待重启生效。

## ADDED Requirements

### Requirement: 查看系统设置

系统 SHALL 提供需要登录会话的设置查询接口，返回每个参数的键、分组、当前生效值、默认值、来源（默认值 / 配置文件 / 环境变量）、生效方式（即时 / 需重启）、是否只读。敏感参数（`DATABASE_URL`、`SESSION_SECRET`）MUST 仅返回脱敏后的值，MUST NOT 返回完整明文。`DATABASE_URL` 脱敏规则：密码整体替换为固定 `******`（不泄露长度）；服务器地址保留首尾各 2 个字符、中间替换为 `***`（长度不足 5 个字符时整体替换为 `***`）；协议、用户名、端口、库名与查询参数原样保留。`SESSION_SECRET` 脱敏规则：保留首尾各 2 个字符、中间替换为固定 `****`（长度不足 9 个字符时整体替换为 `****`）。`ADMIN_ACCOUNTS` MUST 仅返回账号数量，且只读。

#### Scenario: 已登录查询
- **WHEN** 已登录管理员请求设置列表
- **THEN** 返回全部参数及其当前生效值、来源与生效方式

#### Scenario: 敏感参数脱敏回显
- **WHEN** `DATABASE_URL` 为 `postgres://app:s3cret@db-prod.example.com:5432/hub`，`SESSION_SECRET` 为 `abcdefghijklmnop`，管理员查询设置列表
- **THEN** `DATABASE_URL` 返回 `postgres://app:******@db***om:5432/hub`，`SESSION_SECRET` 返回 `ab****op`，响应体中不出现密码或完整密钥

#### Scenario: 未登录
- **WHEN** 未携带有效会话请求设置接口
- **THEN** 返回 401

### Requirement: 修改系统设置

系统 SHALL 支持批量修改可编辑参数。更新请求 MUST 先整体校验再落盘：任一参数校验失败时，所有参数均不保存。校验规则 SHALL 与启动时一致：`LOG_RETENTION_DAYS`、`SESSION_TTL_HOURS`、`LOG_QUEUE_SIZE`、`MAX_REQUEST_BODY_BYTES`、`DB_MAX_CONNS` 为正整数；`LOG_LEVEL` 为 `debug` / `info` / `warn` / `error` 之一；`SWAGGER_ENABLED` 为布尔值；`HTTP_ADDR` 为合法监听地址；`DATABASE_URL` 为合法 PostgreSQL 连接串且可连通；`SESSION_SECRET` 长度不少于 16 个字符。未出现在请求中的参数 MUST 保持不变。敏感参数的提交值若与当前脱敏回显值完全一致，MUST 视为未修改；若提交值仍含脱敏占位（密码为 `******`、服务器地址或密钥含 `***` / `****` 占位）但与回显值不一致，MUST 以 400 拒绝并提示填写完整值，不得把占位文本当作真实值保存。

#### Scenario: 合法修改
- **WHEN** 管理员提交 `LOG_LEVEL=debug` 与 `SESSION_TTL_HOURS=24`
- **THEN** 两项均被保存，响应返回更新后的设置

#### Scenario: 校验失败整体回滚
- **WHEN** 管理员同时提交合法的 `LOG_LEVEL=warn` 与非法的 `LOG_RETENTION_DAYS=0`
- **THEN** 返回 400 并指出 `LOG_RETENTION_DAYS` 非法，`LOG_LEVEL` 也不被保存

#### Scenario: 数据库连接串不可连通
- **WHEN** 管理员提交语法正确但无法连通的 `DATABASE_URL`
- **THEN** 返回 400 说明连接失败，原值不变

#### Scenario: 提交未改动的脱敏值不覆盖
- **WHEN** 管理员保存时 `SESSION_SECRET` 仍为回显的 `ab****op`（或请求中不含该字段）
- **THEN** 原 `SESSION_SECRET` 保持不变

#### Scenario: 提交残缺的脱敏值被拒绝
- **WHEN** 管理员把 `DATABASE_URL` 改成 `postgres://app:******@db-new:5432/hub`（密码仍是占位符）
- **THEN** 返回 400 提示请填写完整连接串，原值不变

#### Scenario: 替换为完整新值
- **WHEN** 管理员提交完整的 `postgres://app:newpw@db-new.example.com:5432/hub` 且可连通
- **THEN** 保存成功，之后回显为脱敏形式

#### Scenario: 只读参数不可改
- **WHEN** 请求中包含 `ADMIN_ACCOUNTS`、`APP_ENV` 等只读参数
- **THEN** 返回 400，且不保存任何内容

### Requirement: 环境变量优先与锁定

加载优先级 SHALL 为：进程环境变量 > 覆盖文件 > `.env.<APP_ENV>` > 默认值。被进程环境变量设置的参数 MUST 被标记为只读（来源“环境变量”），页面展示锁定原因；对其的修改请求 MUST 被拒绝。

#### Scenario: 环境变量锁定
- **WHEN** 进程环境中已设置 `LOG_LEVEL`，管理员尝试修改它
- **THEN** 返回 409，提示该参数由环境变量控制，需在部署侧修改

#### Scenario: 覆盖文件覆盖 .env
- **WHEN** `.env.local-dev` 中 `LOG_LEVEL=info`，覆盖文件中 `LOG_LEVEL=debug`，且进程环境未设置
- **THEN** 启动后生效值为 `debug`，来源为配置文件

### Requirement: 持久化到配置文件

保存成功的参数 SHALL 写入 `<ENV_DIR>/settings.<APP_ENV>.json`，采用临时文件加原子重命名，保证写入中途失败不损坏已有内容；系统 MUST NOT 修改原 `.env.<APP_ENV>` 文件。文件不存在时 SHALL 视为无覆盖项，行为与未引入本能力前一致。覆盖文件包含敏感值，文件权限 MUST 为仅属主可读写。

#### Scenario: 保存后重启仍有效
- **WHEN** 管理员保存 `LOG_QUEUE_SIZE=20000` 后重启服务
- **THEN** 重启后生效值为 20000

#### Scenario: 目录不可写
- **WHEN** 保存时 `ENV_DIR` 不可写
- **THEN** 返回 500 并给出“配置目录不可写”的明确错误，内存中的运行值不发生变化

#### Scenario: 原 .env 不被改动
- **WHEN** 管理员保存任意设置
- **THEN** `.env.<APP_ENV>` 文件内容保持不变

### Requirement: 即时生效参数

`LOG_LEVEL`、`LOG_RETENTION_DAYS`、`SESSION_TTL_HOURS`、`MAX_REQUEST_BODY_BYTES` 保存成功后 SHALL 在不重启的情况下生效：日志级别立即用于之后的日志输出；会话 TTL 仅用于之后新签发的会话，已签发会话不受影响；请求体上限立即用于之后的网关请求；日志保留天数用于下一轮分区维护。

#### Scenario: 日志级别热更新
- **WHEN** 管理员把 `LOG_LEVEL` 从 `info` 改为 `debug`
- **THEN** 之后的 debug 日志立即输出，服务无需重启

#### Scenario: 请求体上限热更新
- **WHEN** 管理员把 `MAX_REQUEST_BODY_BYTES` 调小为 1024 后发送 2048 字节的网关请求
- **THEN** 该请求因超限被拒绝

#### Scenario: 会话 TTL 不影响旧会话
- **WHEN** 管理员把 `SESSION_TTL_HOURS` 从 12 改为 1
- **THEN** 已登录会话保持原有效期，新登录的会话有效期为 1 小时

### Requirement: 需重启参数的待生效提示

`HTTP_ADDR`、`DATABASE_URL`、`DB_MAX_CONNS`、`LOG_QUEUE_SIZE`、`SWAGGER_ENABLED`、`SESSION_SECRET` 保存成功后 SHALL 仅持久化，不改变运行中的行为。系统 MUST 对比“已保存值”与“当前进程运行值”，不一致的参数标记为“待重启生效”并在响应与页面中列出。

#### Scenario: 保存后标记待重启
- **WHEN** 管理员保存 `DB_MAX_CONNS=20`（运行值为 10）
- **THEN** 该参数返回“待重启生效”，运行中的连接池大小不变

#### Scenario: 改回运行值后取消标记
- **WHEN** 管理员把 `DB_MAX_CONNS` 又改回当前运行值 10
- **THEN** 该参数不再标记为待重启生效

#### Scenario: 会话密钥变更的影响提示
- **WHEN** 管理员修改 `SESSION_SECRET`
- **THEN** 响应与页面提示“重启后所有现有会话失效，需要重新登录”

### Requirement: 操作审计与脱敏日志

每次成功的设置变更 SHALL 记录一条日志，包含操作账号与被修改的参数键；敏感参数 MUST 仅记录键名，不记录旧值或新值；非敏感参数记录新旧值。

#### Scenario: 记录变更
- **WHEN** 管理员 admin 修改 `LOG_LEVEL` 与 `SESSION_SECRET`
- **THEN** 日志包含 admin、`LOG_LEVEL` 的新旧值，以及 `SESSION_SECRET` 被修改的事实，但不含密钥内容

### Requirement: 系统设置管理页面

管理端 SHALL 在“平台管理”分组下提供“系统设置”页面，按分组（服务、数据库、日志、会话与安全）展示参数，每项标注来源与生效方式；环境变量锁定项和只读项禁用输入；敏感项展示脱敏值，用户点击“修改”后清空并输入完整新值，不修改则原样提交脱敏值（视为未改动）；存在待重启参数时页面顶部 MUST 显示提示及待生效列表。

#### Scenario: 页面入口
- **WHEN** 已登录管理员打开侧边栏
- **THEN** “平台管理”下可见“系统设置”入口，点击进入设置页面

#### Scenario: 保存成功反馈
- **WHEN** 管理员修改即时生效参数并保存
- **THEN** 页面提示保存成功并显示新值，无待重启提示

#### Scenario: 保存后提示重启
- **WHEN** 管理员修改需重启参数并保存
- **THEN** 页面显示待重启提示并列出该参数

#### Scenario: 锁定项禁用
- **WHEN** 某参数由环境变量控制
- **THEN** 该参数输入框禁用，并显示“由环境变量控制”
