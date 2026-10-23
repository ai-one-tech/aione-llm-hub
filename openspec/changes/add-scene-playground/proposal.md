## Why

场景上线前后缺少一个便捷的方式验证"场景效果"与"调用连通性"：调用方只能自己写代码或用 curl 调 `/v1/chat/completions`。需要一个管理端内的测试页面，完全走对外的 OpenAI 协议接口，让测到的结果等同于真实调用方看到的结果，并保留测试历史便于复现与对比。

## What Changes

- 新增前端页面「场景测试」（侧边栏「工作空间」组），流程为：先选 API Key → 用标准 OpenAI SDK `models.list()` 获取该 Key 可调用的场景 → 选场景 → 发送调用。
- OpenAI 协议的模型列表 `GET /v1/models` 与模型检索 `GET /v1/models/{sceneCode}` 在标准字段之外，每项额外返回该场景当前生效版本的变量定义（`variables`）与场景描述（`description`），供调用方与测试页生成输入。
- 输入支持三种模式，对应网关三种语义：变量表单（按上述 `variables` 生成）、原始 JSON 对象、纯文本（消息原样透传）。
- 支持 `stream`、`debug`、`biz_id` 选项；展示回复、`X-Trace-Id`（可跳转调用日志）、耗时、首 token 耗时、usage，以及 debug 回显的上游请求。
- 新增测试会话持久化：会话与消息落库，**按操作人私有**；不保存明文 API Key，仅保存 `api_key_id`。
- 测试调用带请求头 `X-Call-Source: playground`，网关将其记入 `call_log.source`；**评测集从调用日志拉取时排除测试调用**，调用日志列表仍可见并带「测试」标识、可筛选。
- 前端新增 `openai` 依赖。

## Capabilities

### New Capabilities
- `scene-playground`: 场景测试页面的交互流程（选 Key、发现场景、三种输入模式、流式与 debug、结果展示）及测试会话的持久化与操作人私有可见性。
- `gateway-model-info`: 模型列表与检索接口返回场景描述、变量定义等额外信息。
- `call-log-source`: 调用日志的调用来源标记（`source`），以及评测集拉取日志时排除测试来源的规则。

### Modified Capabilities
<!-- openspec/specs/ 目前为空，无已归档的既有能力需要修改 -->

## Impact

- **后端**：新增迁移 `000013`（`call_log.source` 列；`playground_session`、`playground_message` 表，启用 RLS）；网关读取 `X-Call-Source`；`/v1/models` 与 `/v1/models/{model}` 返回描述与变量定义；评测集 `logFilter` / `AddFromLogIDs` / `Count` / `ListInputs` 排除 `playground`；新增管理端会话 CRUD 接口；调用日志查询增加 `source` 筛选与返回字段。
- **前端**：新增 `features/playground`、路由、侧边栏入口；`api/client.ts` 增加会话接口；`package.json` 增加 `openai`。
- **兼容性**：`source` 默认 `api`，存量日志与外部调用方行为不变；该请求头可被任何调用方携带，仅作"不被拉取"的标记，不是安全边界。
- **用量看板**：测试调用仍计入用量（确实消耗 token）。
