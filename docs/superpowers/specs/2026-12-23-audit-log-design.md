# 审计日志（Audit Log）设计

日期：2026-12-23　状态：待确认

## 1. 背景与目的

平台目前只有调用日志（`call_log`），没有管理操作审计。超级管理员无法回答"谁、什么时候、对什么做了什么"。
本需求新增「审计」页面与接口，**仅超级管理员可见、可调用**，记录管理端的所有写操作与关键安全事件，用于合规留痕和追责。

## 2. 目标 / 非目标

**目标**
- 记录所有管理端写操作：登录、登出、改密、重置密码、新建/更新/删除用户、工作空间、成员、邀请、场景及版本、供应商/模型、虚拟密钥、MCP 令牌、评测集/任务、系统设置、SQL 控制台等。
- HTTP 管理接口和 MCP 工具两个入口都覆盖，并区分来源。
- 审计记录与业务写入在同一个数据库事务内，业务回滚则审计一并回滚。
- 覆盖面可被自动检查：新增写库查询但没有登记审计策略时，CI 失败。
- 敏感值（密码、令牌、密钥）永不落入审计内容。

**非目标**
- 不记录读操作（查询、列表）。
- 不记录逐行的前后值快照，也不提供"回滚/还原"能力（这是只做应用层埋点的取舍）。
- 不审计网关调用链路（`call_log`、`usage_daily_stat` 已有自己的日志）。
- 不防御拥有数据库账号的人直接改库；SQL 控制台只记 SQL 原文与影响行数。

**反目标**：审计写入失败不能拖垮业务以外的东西；也不能因为审计让高频接口明显变慢。

## 3. 方案选择

| 方案 | 结论 |
|---|---|
| A. 数据库触发器 | 未采用：用户明确选择只做应用层埋点。 |
| **B. 应用层埋点（采用）** | 语义清晰、实现简单；用"仓储层同事务写入 + 覆盖守卫测试"弥补容易漏的缺点。 |
| C. pgx QueryTracer | 未采用：拿不到业务语义，参数含密钥。 |

## 4. 设计

### 4.1 数据表 `audit_log`

平台级表，不启用 RLS（只有超管接口读取）。迁移序号接 `000028`。

| 字段 | 说明 |
|---|---|
| `id` bigserial | 主键 |
| `created_at` timestamptz | 发生时间 |
| `operator` text | 登录账号名；未登录事件（登录失败）为尝试的账号名；系统任务为 `system` |
| `operator_id` bigint null | 管理员 ID |
| `workspace_id` bigint null | 涉及的工作空间 |
| `source` text | `http` / `mcp` / `sql_console` / `system` |
| `ip` text | 客户端 IP |
| `action` text | 动作码，如 `user.create`、`auth.login_failed`，见 4.4 |
| `target_type` text | 对象类型，如 `user`、`scene`、`api_key` |
| `target_id` text | 对象 ID（字符串，兼容各种主键） |
| `target_name` text | 对象名称（便于列表直接展示） |
| `success` bool | 是否成功（登录失败等事件为 false） |
| `summary` text | 一句话中文摘要 |
| `detail` jsonb | 结构化细节：变更字段名、新旧值（已脱敏）、请求参数摘要等 |

索引：`(created_at desc)`、`(operator, created_at desc)`、`(action, created_at desc)`、`(target_type, target_id)`。
防篡改：加触发器拒绝对该表的 UPDATE / DELETE（保留期限清理走专用函数或带开关）。

### 4.2 写入机制（覆盖面的核心）

1. 新增 `internal/audit` 包：`Entry` 结构 + `Record(ctx, q *sqlc.Queries, e Entry) error`。`Record` 自动从 `reqctx` 补全操作人、来源、IP；新增 sqlc 查询 `InsertAuditLog`。
2. **在仓储层写入，与业务 SQL 共用同一个事务**。仓储的写方法已经统一运行在 `withWorkspace` / `withBypass` 的 `fn(q)` 里，业务 SQL 之后紧接着调用 `audit.Record(ctx, q, ...)` 即可，无需改变事务传递方式。
3. `workspace_member.go`、`invitation.go` 自行 `pool.Begin` 的事务，同样在其事务内调用 `Record`。
4. `reqctx` 扩展：`WithSource`、`WithClientIP`。HTTP 在 `requireSession` 后设置；MCP 在令牌鉴权后设置（`source=mcp`，操作人为令牌所属用户）。
5. 审计写入失败：返回错误并让整个业务事务回滚（审计不可丢）。

### 4.3 需要应用层单独埋点的事件（不经过 sqlc 写入或语义特殊）

- `auth.login_success` / `auth.login_failed`（失败也记，账号不存在时 `operator` 记尝试名，不泄露是否存在）
- `auth.logout`
- `auth.change_password`（本人改密）、`user.reset_password`（超管重置）
- `auth.register`、`invitation.accept`（邀请注册/接受）
- `setting.update`（系统设置；敏感项值脱敏，只记键名与"已修改"）
- `sql_console.exec`（SQL 原文截断到 2000 字符、影响行数、是否成功、耗时）；替换现有的 `slog.Warn`。控制台是单独事务，需要在其内部或之后单独写入，**即使 SQL 执行失败也要记录**（独立事务写入）。
- `scene.import` / `provider.transfer` 等批量导入导出，记录一条汇总（数量、结果），不逐行展开。

### 4.4 审计登记表与覆盖守卫

新增 `internal/audit/registry.go`，列出**每一条**写入型 sqlc 查询（按名称）及其策略：

- `Audited{Action: "user.create"}`：必须审计
- `Exempt{Reason: "..."}`：明确豁免，必须写理由

**守卫测试**（单测，进入 CI）：
1. 扫描 `internal/infra/db/sqlc/*.sql.go`，提取 SQL 含 `INSERT` / `UPDATE` / `DELETE` 的查询名；
2. 与登记表对比：未登记的 → 测试失败；登记表中已不存在的 → 测试失败；
3. 对 `Audited` 的查询，再扫描仓储层源码，要求同一函数内出现 `audit.Record`（静态近似检查）。

这样新增写库查询时，开发者必须显式选择"审计"或"豁免并写理由"。

### 4.5 排除清单（本设计的默认决定，可调整）

不审计，登记为 `Exempt`：
- `call_log`、`usage_daily_stat`（按你的要求，日志类）
- `audit_log` 自身
- `schema_migrations`
- `email_verification_code`（验证码流水；发送/校验的结果由登录、注册事件覆盖）
- `playground_message`、`playground_session` 的追加与触碰（调试台对话，高频且属个人内容；**会话的创建/删除仍记录**）
- `eval_run_result`（评测运行结果，批量写入；评测任务的创建/启动/取消/删除仍记录）
- 心跳类更新：`TouchAdminUserLogin`（由 `login_success` 覆盖）、`TouchMcpToken`、`TouchApiKeys`、`TouchPlaygroundSession`
- 过期清理：`DeleteExpiredEmailCodes`

### 4.6 敏感信息处理

`detail` 中永不写入：密码、`password_hash`、令牌明文/哈希、虚拟密钥明文、供应商 API Key、邀请 token、SESSION_SECRET、DATABASE_URL 等。统一通过 `audit.Redact(map)` 处理，黑名单键名匹配（`password`、`token`、`secret`、`key`、`api_key`、`hash`）。更新类事件只记录"哪些字段被修改"，敏感字段仅记 `"***已修改"`。

### 4.7 查询接口

均挂 `requireSuper()`，补 swagger 注解并重新生成 `schema.d.ts`（`make gen-client`）。**不开放 MCP 工具**。

- `GET /api/admin/audit-logs`：筛选 `operator`、`action`、`targetType`、`source`、`success`、`from`、`to`、`keyword`（匹配 summary / target_name），分页 `page`、`pageSize`，默认按时间倒序。
- `GET /api/admin/audit-logs/{id}`：详情（含 `detail`）。
- `GET /api/admin/audit-logs/actions`：动作码字典，供前端筛选下拉（也可前端写死，由实现者决定）。

### 4.8 前端

- 新增 `features/audit` 与路由 `/audit`；侧边栏放在「设置」分组，位于「数据库管理」之后、「系统设置」之前，带与它们一致的超管盾牌图标；非超管不显示菜单且路由守卫拦截。
- 页面：顶部筛选栏（操作人、动作、对象类型、来源、结果、时间范围、关键字）+ 表格（时间、操作人、来源、动作、对象、结果、IP、摘要）+ 点击行打开详情对话框（展示 `detail` JSON）。
- 遵循现有页面规范（参考「数据库管理」「请求日志」页的布局、表格、分页组件）。

### 4.9 保留期限

默认**保留 365 天**，由后台定时任务清理（复用 `call_log` 分区清理的调度方式或简单的每日任务），天数做成系统设置项 `AUDIT_RETENTION_DAYS`，0 表示永久保留。清理动作本身记一条 `system` 审计。

## 5. 动作码一览（首批）

`auth.login_success|login_failed|logout|change_password|register`、
`user.create|update|reset_password|set_status|delete|set_workspaces`、
`workspace.create|update|delete`、
`member.set_role|remove|add`、
`invitation.create|resend|revoke|accept`、
`scene.create|update|delete|copy|import`、
`scene_version.create|update|activate|archive`、
`provider.create|update|delete|set_status|sync_models|transfer`、
`model.create|update|delete|set_status`、
`api_key.create|update|delete|set_status`、
`mcp_token.create|delete|set_status`、
`eval_dataset.create|update|delete|import`、`eval_dataset_item.create|update|delete`、
`eval_task.create|start|cancel|delete`、`eval_candidate.publish`、
`playground_session.create|delete`、
`setting.update`、`sql_console.exec`、`audit.purge`。

## 6. 测试

遵循"只写核心单测"：
- 覆盖守卫测试（4.4）；
- `Redact` 脱敏单测；
- 一个仓储集成测试：业务写入回滚时审计也回滚；
- 查询接口权限测试：非超管 403。

## 7. 交由实现者决定

动作码字典接口 or 前端常量；`detail` 的具体字段结构；定时清理的调度实现；守卫测试中"同一函数内出现 audit.Record"的静态检查具体写法。

## 8. 风险与取舍

- 应用层埋点依赖开发者自觉，守卫测试只能保证"登记了"，不能保证"登记对了"，靠 code review 补足。
- SQL 控制台只记 SQL 原文，看不到逐行变化。
- 审计与业务同事务，审计表写入异常会让业务失败；换来的是不丢记录。
