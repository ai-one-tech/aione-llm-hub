## Context

动机与范围见 proposal.md；行为契约见 specs。以下为影响方案的现状与约束：

- 网关 `POST /v1/chat/completions` 的 `model` 为 sceneCode；最后一条 user 消息为 JSON 对象时渲染模板，为非 JSON 文本时原样透传；`debug=true` 时回显上游请求（非流式为顶层 `debug`，流式为首个 data 事件）；响应头带 `X-Trace-Id`。
- `GET /v1/models` 返回当前 Key 白名单过滤后的 sceneCode 列表，`GET /v1/models/{model}` 返回单个；二者原先都只有标准字段，不含变量定义。
- 前端与网关同源（开发期 vite 代理 `/v1`，生产由 Go 托管 dist），无需处理 CORS。
- 管理端已有 `apiKeyApi.detail(id)` 返回明文 Key。
- `call_log` 为按日分区表，带 RLS；`entry_type` 有 CHECK 约束，表示协议类型。
- 管理端会话鉴权为 session，`reqctx.Operator(ctx)` 可取操作人。

## Goals / Non-Goals

**Goals:**
- 测试链路与外部调用方完全一致（同一接口、同一 Key、同一鉴权）。
- 测试调用在评测集拉取处被可靠排除，其余日志与用量行为不变。
- 会话持久化且按操作人私有。

**Non-Goals:**
- 不做多轮上下文拼接：网关只看最后一条 user 消息，会话中的多条消息是"多次独立调用的历史"，不是对话上下文。
- 不做"从调用日志回放到测试页"。
- 不保存明文 Key；不做会话分享、导出。
- `source` 不是安全边界，不用于鉴权或配额。

## Decisions

**D1：前端直连对外 API，用标准 `openai` SDK。**
`new OpenAI({ apiKey, baseURL: location.origin + '/v1', dangerouslyAllowBrowser: true, defaultHeaders: { 'X-Call-Source': 'playground' } })`。备选：由管理端后端代理转发——会绕过真实鉴权链路，测不出 Key 白名单、过期等问题，且要在后端持有明文 Key，否决。
- 取 `X-Trace-Id` 用 SDK 的 `.withResponse()`；`debug`、`biz_id` 不在 SDK 类型内，通过请求体额外字段传入（类型断言）。
- 流式 debug 事件是 `choices` 为空、带顶层 `debug` 的 chunk，需在消费 chunk 时单独识别，不拼入回复。

**D2：Key 与场景发现。**
选中 Key 后调用 `apiKeyApi.detail(id)` 取明文，仅置于组件状态；之后 `models.list()` 得到场景。切换 Key 即重建 client 并清空场景与输入。

**D3：变量定义由模型列表/检索接口返回。**
`GET /v1/models` 的每一项与 `GET /v1/models/{sceneCode}` 在标准字段（`id/object/created/owned_by`）之外统一追加 `description`（场景名称与描述合并为「名称 - 描述」，描述为空时仅名称，因为场景的编码对人不友好，调用方通常需要名称才能辨认）与 `variables`（数组，元素含 `name`、`required`、`default`、`description`），取自该场景**当前生效版本**。列表一次带出全部场景的变量，页面选场景后**无需再调用检索接口**，也不依赖任何管理端场景接口。实现上以一条联表查询（场景 ⨝ 生效版本）取出，避免逐个场景加载。检索接口保留，供只关心单个场景的调用方使用。鉴权与白名单不变：检索时无权/无生效版本返回 404；列表只含有权且有生效版本的场景。备选：页面走管理端 `sceneApi`——会让测试链路混入内部接口，且管理端读到的是"最新版本"而非"生效版本"，与真实调用不一致，否决。
- 追加字段对标准 OpenAI 客户端向后兼容（未知字段被忽略）；JS SDK 保留未知字段，可通过类型断言读取。
- 无变量的场景 `variables` 返回空数组而非省略。
- 代价：列表响应体随场景数和变量数增长；单工作空间场景数量有限，可接受。

**D4：来源标记用独立列 + 请求头，不复用 `entry_type`/`biz_id`。**
`call_log` 新增 `source TEXT NOT NULL DEFAULT 'api'`，CHECK 限定 `('api','playground')`。网关读取 `X-Call-Source`，仅精确等于 `playground` 时记为 `playground`，其余一律 `api`。备选：用 `biz_id` 前缀约定——会与业务方自己的 biz_id 冲突且无法索引区分，否决；扩展 `entry_type`——语义混淆并需改 CHECK，否决。
- 对分区表执行 `ADD COLUMN ... DEFAULT`，PostgreSQL 会级联到所有分区；常量默认值为元数据变更，不重写数据。
- 评测集排除点集中于 `logFilter`、`logs.Count`、`logs.ListInputs`、`InputsByIDs` 的 SQL 谓词 `source <> 'playground'`。`AddFromLogIDs` 在查到测试日志时显式报错而不是静默丢弃，避免用户误以为已加入。
- 用量统计写入路径不变，因此测试调用仍计入。

**D4a：请求头可被伪造。** 外部调用方也能带该头，其调用同样不会被评测集拉取；这只影响样本筛选，无安全后果，接受。

**D5：会话数据模型与私有化。**
- `playground_session(id, workspace_id, created_by, title, api_key_id, scene_code, input_mode, options JSONB, created_at, updated_at, deleted_at)`；
- `playground_message(id, session_id, workspace_id, role, content, status, error_msg, trace_id, biz_id, latency_ms, first_token_ms, prompt_tokens, completion_tokens, debug JSONB, raw_response TEXT, created_at)`。
- 两表启用 RLS（`workspace_id`，与现有表一致）；私有化由 usecase 层以 `created_by = Operator` 过滤，越权按 404 处理（不暴露存在性）。消息表冗余 `workspace_id` 以便 RLS，消息的归属校验经会话完成。
- `api_key_id` 不设外键（Key 可被逻辑删除，历史需保留）。
- 备选：把消息塞成会话上的一个 JSONB 数组——追加需整体重写、无法按消息查询，否决。

**D5a：原始响应入库。** 前端把每次调用收到的原始响应（与 debug 开关无关）（非流式为去掉 `debug` 字段的响应体，流式为逐事件一行）随消息一并保存到 `raw_response`，便于历史会话复盘，与调用日志里的"响应体"对应。应用层限制单条 256KB，超出截断并标注，避免流式大响应撑大表。迁移 `000014` 增列（`000013` 已在环境中执行，不修改旧迁移）。备选：不入库只在当前页显示——刷新后丢失，不利于复盘，否决。

**D6：保存时机与接口。**
前端在一次调用结束（成功、失败、流中断）后调用管理端接口保存，而不是调用前保存。接口：
- `GET /api/admin/playground/sessions`（分页，仅本人）
- `POST /api/admin/playground/sessions`（新建）
- `GET /api/admin/playground/sessions/:id`（含消息）
- `PUT /api/admin/playground/sessions/:id`（改标题）
- `DELETE /api/admin/playground/sessions/:id`
- `POST /api/admin/playground/sessions/:id/messages`（追加一对"用户输入 + 结果"消息，并同步会话的 scene/mode/options、刷新 `updated_at`）

均属工作空间级路由（需 `X-Workspace-Id`）。前端保存失败只提示不影响当次结果展示。

**D7：调用日志联动。**
调用日志页读取 URL 搜索参数 `traceId` 并带入既有筛选；日志详情/列表展示 `source` 与"测试"标识，列表增加来源筛选。

**D8：侧边栏与路由。** 新增 `/playground`，入口「场景测试」放在「工作空间」组；会话列表为页面左侧栏。

## Risks / Trade-offs

- [明文 Key 经管理端接口下发到浏览器] → 该接口已存在且受 session 保护；Key 仅留内存，不进 localStorage、不入库、不写日志。
- [浏览器直调要求 `dangerouslyAllowBrowser`] → 这是用户自己的 Key 在自己浏览器里使用的测试页，风险可接受；在代码注释中说明原因。
- [流式中断导致消息保存不完整] → 中断也保存，`status = interrupted`，保留已收到的内容。
- [调用成功但保存失败，造成历史缺失] → 提示用户，并保留当前页面内容；不做离线重试。
- [会话与消息无限增长] → 沿用删除接口；首版不做自动清理，列表分页。
- [调用日志被清理后 trace 链接失效] → 页面以文案提示"日志可能已被清理"，消息本身不依赖日志。
- [`source` 增列需对大分区表执行 DDL] → 常量默认值不重写数据，仅短暂持锁；迁移前评估分区数量与低峰执行。

## Migration Plan

1. 部署迁移 `000013`（`call_log.source`、两张会话表及 RLS、索引）。
2. 部署后端（网关读头、评测集排除、会话接口、日志筛选）。
3. 部署前端（新增页面与依赖）。

顺序保证旧前端不受影响。回滚：前端与后端可独立回退；`000013` 的 down 脚本删除会话表并移除 `source` 列，回滚后评测集重新可拉取到测试调用，需知悉。

## Open Questions

- 会话保留期是否需要与调用日志保留期联动清理（可后续独立决定，不影响本次范围）。
