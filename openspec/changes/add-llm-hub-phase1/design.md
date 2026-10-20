## Context

动机与范围见 `proposal.md`；总体架构、分层、数据模型见仓库根的 `概要设计.md`（v1.2），本文只记录落地时的技术决策与对设计文档的细化。

现状（已存在，不重做）：
- 后端 `apps/server` 已有 Clean Architecture 目录骨架、`infra/config`（五环境加载）、`infra/db/pool.go`（pgxpool）、sqlc 配置（schema 取自 `migrations/`）、swag 注解样例，以及 `workspace` 表 + `GET /api/admin/workspaces` 一条纵向切片，作为后续切片的写法参照（port → repository → usecase → handler → router 装配）。
- 前端 `apps/web` 为 shadcn-admin 模板，含示例页面（dashboard/users/tasks/chats 等）与 `code-inspector-plugin`。
- 根 `Makefile` 已有 `swag`、`sqlc`、`build-server`、`run-server`、`test-server`；缺少 `migrate` 目标。

约束：Go + gin、`net/http` 透传、sqlc + pgx/v5、不引入第三方 LLM SDK / ORM / DI 框架；PostgreSQL > 12；单实例起步。

## Goals / Non-Goals

**Goals:**
- 按垂直切片自下而上交付一期 M1~M7，每个切片可独立验证（迁移 → 查询 → 用例 → 接口 → 前端页面）。
- 网关热路径附加耗时 ≤ 20ms（不含模型），日志/统计全部异步。
- 工作空间隔离做到「应用层仓储 + 数据库 RLS」双保险。

**Non-Goals:**
- 评测集/评测任务功能（M8/M9）、价格成本、限流配额、灰度、告警、非 chat 模型类型。
- 多实例缓存一致性（一期单实例；仅预留失效接口）。
- API Key / 供应商凭证加密存储（设计文档明确一期明文，列表脱敏）。
- Redis、消息队列、对象存储。

## Decisions

### D1 迁移工具与 sqlc 共用 schema 目录
使用 `golang-migrate`，迁移文件放 `apps/server/migrations/`（已被 sqlc 当作 schema 来源）。启动时**不**自动迁移，由 `make migrate-up` 显式执行（避免多实例/生产误迁移）；同时在 `cmd` 提供只读的「迁移版本检查」，版本落后时启动失败。
备选：启动自动迁移 —— 否决，生产风险高且与「APP_ENV 防误连」的保守取向不一致。

### D2 工作空间隔离：仓储强制传 workspace + RLS 兜底
- 所有工作空间级表启用 RLS，策略为 `workspace_id = current_setting('app.workspace_id', true)::bigint`。
- 仓储层通过 `WithWorkspace(ctx, wsID, fn)` 开启事务并执行 `SELECT set_config('app.workspace_id', $1, true)`（事务级，连接归池后自动清除），再在该事务内跑 sqlc 的 `Queries`。仓储不暴露裸 `pool` 查询入口。
- 应用连接使用**非表所有者、非超级用户**角色（RLS 对表所有者默认不生效；迁移里 `ALTER TABLE ... FORCE ROW LEVEL SECURITY` 兜底）。
- 平台级表（provider、model、workspace 自身）不启用 RLS。
- 网关热路径中，Key 校验/Scene 版本加载走缓存，缓存未命中才进入 `WithWorkspace`；`api_key` 因需先按 Key 值反查工作空间，使用一条**不受 RLS 约束的专用查询**（仅限 `api_key` 的 by-key 查找，通过独立的受限角色/`SECURITY DEFINER` 函数实现），其余表一律受 RLS 保护。
备选：仅靠 `WHERE workspace_id`（易漏）；每工作空间一个 schema（迁移成本高）—— 均否决。

### D3 管理端会话：HMAC 签名 Cookie
`ADMIN_ACCOUNTS` 的密码哈希使用 bcrypt（`golang.org/x/crypto/bcrypt`，设计文档允许 argon2/bcrypt 择一，bcrypt 与现有 `.env.example` 占位一致）。会话为自实现的 `base64(payload).HMAC-SHA256`，payload 含用户名与过期时间，Cookie 设 `HttpOnly`、`SameSite=Lax`，`prod`/`uat` 下加 `Secure`；有效期用可选环境变量 `SESSION_TTL_HOURS`（默认 12）。不引入 JWT 库：无服务端状态、无吊销需求，登出仅清 Cookie。
前端开发期通过 Vite 代理 `/api` 与 `/v1` 到后端，避免 CORS 与跨域 Cookie。

### D4 管理端工作空间上下文用请求头
管理端工作空间级接口读取请求头 `X-Workspace-Id`；中间件校验其存在且未删除后注入 `context`。所有账号可访问全部工作空间（设计文档 8.3），故无需成员校验。工作空间 CRUD 与 provider/model 接口不要求该头。
备选：路径前缀 `/workspaces/{id}/...` —— 前端切换空间时改动面更大，且 OpenAPI 客户端会重复生成；选择头方式。

### D5 网关调用链路（`usecase/gateway`）
```
鉴权(Key缓存) → 白名单 → 取生效版本(缓存) → 渲染 → 构造上游请求 → Provider.Invoke/InvokeStream
   → (首字节前失败 & 有降级) 切降级重试 → 产出事件 → defer 守卫投递日志事件
```
- 两个入口只负责「取 sceneCode 与变量」，之后复用同一 `Execute`。OpenAI 入口在 `adapter/http` 做变量提取，错误体映射为 OpenAI 风格。
- 用例层不依赖 gin：`Execute` 接收 `Sink` 接口（`WriteHeader`、`WriteChunk([]byte)`、`Flush`），流式写出与 `Flusher` 由 `adapter/http` 实现；客户端断开通过 `ctx` 取消。
- 渲染：自实现 `{{var}}` 替换（正则匹配 `\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`），变量值统一转字符串，非字符串（对象/数组）序列化为 JSON；未提供且无默认值的必填变量返回 400。提示词模板结构为 messages 数组（`[{role, content}]`），仅对 `content` 做替换。
- 上游请求体：`map[string]any`，由 Scene 版本 `params` 合并（`temperature`、`max_tokens` 等）；调用方同名参数不参与合并。`stream=true` 时设置 `stream_options.include_usage=true`。
- 流式：行缓冲解析 SSE（处理半行/多事件），按相邻 chunk 空闲超时（`time.Timer` 重置）；首字节标志位决定是否允许重试/降级。
- 估算 token：拿不到 usage 时按「字符数/ 约 3~4 近似」估算，并置 `usage_estimated=true`（一期粗估即可，非计费依据）。
- 共享 `http.Client`：自定义 `Transport`（`MaxIdleConnsPerHost`、`IdleConnTimeout`、`ResponseHeaderTimeout`），请求体 `http.MaxBytesReader`，上限用可选环境变量 `MAX_REQUEST_BODY_BYTES`（默认 1 MiB）。

### D6 Provider 适配
`port.Provider` 接口按设计文档 8.1（`Invoke` / `InvokeStream`）。实现两个：
- `openai_compat`：`POST {base_url}/chat/completions`，Bearer 供应商 Key，字节透传。
- `anthropic`：`/v1/messages`，请求侧把 OpenAI messages 转换（system 抽出、`max_tokens` 必填默认值）；响应侧把非流式 JSON 与流式事件（`message_start`/`content_block_delta`/`message_delta`/`message_stop`）转换为 OpenAI chunk，并从 `message_start`/`message_delta` 提取 usage。字段细节以 Anthropic 官方文档为准，实现阶段核对。
`adapter/provider` 的工厂按 `provider.type` 返回实现。

### D7 缓存与失效
进程内 `sync.RWMutex + map`：
- API Key 缓存：key 值 → {workspaceID, 状态, 过期时间, 白名单}，TTL 60s 兜底，停用/删除/修改时主动失效。
- Scene 缓存：`(workspaceID, sceneCode)` → 生效版本快照（含模型、供应商解析结果），TTL 60s，切换生效版本/归档/Scene 删除/模型或供应商变更时主动失效（模型/供应商变更采用清空全部 Scene 缓存，简单可靠）。
- 单实例前提下 TTL 仅作兜底；多实例时再引入版本号轮询（接口已在 `port.Cache` 抽象，预留）。

### D8 日志与用量
- `call_log` 按 `created_at` 日分区（`PARTITION BY RANGE`）。后台 worker：启动时与每日定时确保「今天起未来 N 天」分区存在，删除早于保留期的分区。
- 事件经有界 channel（默认容量 10000，`LOG_QUEUE_SIZE`）→ 单 goroutine 按「满 200 条或 1s」批量 `COPY`/批量 insert；用量聚合在同批内按维度先内存合并，再 `INSERT ... ON CONFLICT DO UPDATE` 累加，减少写放大。
- `api_key.last_used_at` 由同一 worker 批量更新，不在热路径写库。
- 日志 `workspace_id` 需 RLS 保护，分区表 RLS 策略建在父表；检索必须带时间范围上限（默认最近 24h，最大跨度 30d，避免全分区扫描）。
- 日志表含 `entry_type`（`invoke`/`openai`）、`task_type`、`input`/`output` JSONB（设计文档 6.2「输入输出用 JSON」）；规范里的「渲染后提示词」存入 `input` 内。

### D9 评测表仅预留
迁移 `0009_reserve_eval_tables` 一次性创建五张评测表（含 `workspace_id`、通用约定列、必要外键与部分唯一索引），不生成 sqlc 查询、不暴露接口。二期在此基础上增量迁移，避免二期改动破坏一期数据。

### D10 API 契约与前端
- swag 注解覆盖全部管理接口与两个调用入口，分组标签 `admin` / `gateway` / `openai`；调用入口用 `@Security BearerAuth` 标注。
- 前端使用 `@hey-api/openapi-ts`（或 `openapi-typescript` + `openapi-fetch`）从 `docs/swagger.json` 生成客户端；因 swag 输出 Swagger 2.0，生成前用 `swagger2openapi` 转换，`make` 增加 `gen-client` 目标。
- 前端结构：保留模板的布局/主题/组件，业务页面放 `src/features/<name>`，路由放 `src/routes/_authenticated/...`；移除与业务无关的示例页（tasks/chats/apps/users 等）；用 TanStack Query 管理数据，登录态通过 `/api/admin/auth/me` 判断，未登录重定向登录页；顶栏提供工作空间切换，选择写入本地存储并作为 `X-Workspace-Id` 注入。

### D11 实施顺序（垂直切片）
1. 基础设施：迁移工具、统一错误类型与响应、ID/脱敏工具、认证中间件与登录
2. 工作空间 CRUD + RLS 基座（`WithWorkspace`）
3. 供应商/模型
4. Scene 与版本
5. API Key
6. 网关（渲染 → OpenAI 兼容 Provider → 非流式 → 流式 → 降级 → Anthropic → OpenAI 入口 → `/v1/models`）
7. 日志与用量（队列/worker、分区维护、查询接口）
8. 前端各页面随对应后端切片逐个接入
9. 评测表预留迁移、文档与 Docker

## Risks / Trade-offs

- [RLS 对表所有者/超级用户不生效] → 应用使用专用低权限角色并 `FORCE ROW LEVEL SECURITY`，迁移与应用使用不同角色；在集成测试中用应用角色验证「未设置上下文即无数据」。
- [`api_key` 反查绕过 RLS 带来的泄露面] → 仅暴露单一受限查询，返回最小字段；其余操作仍走受 RLS 的仓储。
- [流式 SSE 解析边界（半行、`[DONE]`、keep-alive 注释）易出错] → 解析器单测覆盖拆包/粘包用例；原始字节始终原样转发，旁路解析失败不影响转发。
- [日志队列在崩溃时丢数据] → 设计文档已确认的取舍；增加丢弃/积压指标，优雅停机尽力刷出。
- [日志分区缺失导致写入失败] → 启动即补齐未来分区，写入失败时记录并告警指标；批量插入遇到分区缺失先建分区再重试一次。
- [Anthropic 适配字段差异] → 一期仅支持文本对话与 usage，字段映射集中在适配器内并配套转换单测；不支持的字段（如工具调用）显式返回 400。
- [明文存储 API Key / 供应商凭证] → 设计文档确认的一期取舍；列表与日志脱敏，凭证接口不回显明文；后续可迁移为哈希/KMS。
- [Scene 缓存 TTL 窗口] → 单实例下主动失效即时；TTL 仅兜底。
- [token 估算不精确] → 仅用于展示，用 `usage_estimated` 标记，不作为计费依据（本期无计费）。

## Migration Plan

1. 新增迁移文件（`000002` 起），在 UAT 库先执行；`make migrate-up` 需显式指定 `APP_ENV`，`prod`/`local-prod` 需确认开关。
2. 部署后端新版本（Docker），配置 `ADMIN_ACCOUNTS`、`SESSION_SECRET`、可选新增项（`SESSION_TTL_HOURS`、`LOG_QUEUE_SIZE`、`MAX_REQUEST_BODY_BYTES`）。
3. 前端构建产物由后端或反向代理托管。
4. 回滚：后端镜像可回退；迁移均提供 `down` 脚本（评测预留表与新增表可安全删除），但回滚前需确认无业务数据依赖。已存在的 `GET /api/admin/workspaces` 现需登录，旧调用方（仅内部）需先登录。

## Open Questions

- Anthropic 默认 `max_tokens` 取值（Anthropic 要求必填）：实现阶段取 4096 作为兜底，可由 Scene 版本 `params` 覆盖，若业务有偏好再调整。
- 估算 token 的具体算法（字符比例 vs 引入 tokenizer 库）：先用字符比例，需要更准时再替换，不影响接口。
