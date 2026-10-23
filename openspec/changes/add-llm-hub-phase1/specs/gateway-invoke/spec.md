## Purpose

提供统一的 LLM 调用网关：业务只传 `sceneCode`，网关完成鉴权、版本解析、提示词渲染、上游转发（含流式、重试、降级）并记录日志与用量。

## ADDED Requirements

### Requirement: 自有调用入口

系统 SHALL 提供 `POST /v1/scenes/{sceneCode}/invoke`，请求体含 `variables`、可选 `stream`、可选 `bizId`，鉴权为 `Authorization: Bearer <API Key>`；响应沿用 OpenAI 格式，`traceId` 放在响应头。

#### Scenario: 非流式调用成功
- **WHEN** 携带有效 Key 与完整变量调用已有生效版本的 Scene
- **THEN** 返回 200 与 OpenAI chat completion 格式响应，响应头含 `traceId`

#### Scenario: 变量缺失
- **WHEN** 必填变量未提供
- **THEN** 返回 400 并指出缺失变量名，且不请求上游

#### Scenario: Scene 不存在或无生效版本
- **WHEN** sceneCode 在 Key 所属工作空间内不存在，或没有生效版本
- **THEN** 返回 404

#### Scenario: 工作空间不可指定
- **WHEN** 调用方在请求中传入其他工作空间标识
- **THEN** 该标识被忽略，仍使用 Key 所属工作空间

### Requirement: OpenAI 兼容入口

系统 SHALL 提供 `POST /v1/chat/completions`：`model` 作为 sceneCode；取最后一条 `role` 为 `user` 的消息，其 `content` 按 JSON 对象解析为动态变量；与 Scene 提示词模板合并渲染后传给上游。其余消息、调用方传入的 `temperature`、`max_tokens` 等参数 MUST 被忽略，以 Scene 版本配置为准。错误 MUST 使用 OpenAI 风格错误体。

#### Scenario: 变量取自 user 消息
- **WHEN** 最后一条 user 消息的 content 为 `{"text":"hello"}`
- **THEN** 变量 `text` 被用于渲染，行为与自有入口一致

#### Scenario: user 消息不是 JSON 对象
- **WHEN** 最后一条 user 消息的 content 不是合法 JSON 对象
- **THEN** 返回 400 与 OpenAI 风格错误体

#### Scenario: 调用方参数被忽略
- **WHEN** 请求带 `temperature: 1.5` 而 Scene 版本配置为 0.2
- **THEN** 上游请求使用 0.2

#### Scenario: 错误体格式
- **WHEN** Key 无效
- **THEN** 返回 401，响应体为含 `error` 对象的 OpenAI 风格错误

### Requirement: 模型发现

系统 SHALL 提供 `GET /v1/models`，返回当前 API Key 可调用的 sceneCode 列表（考虑白名单），格式兼容 OpenAI 模型列表。

#### Scenario: 白名单过滤
- **WHEN** Key 白名单为 `[a, b]`，工作空间共有 a、b、c 三个 Scene
- **THEN** 仅返回 a 与 b

### Requirement: 流式转发

当 `stream` 为 true 时，系统 SHALL 以 SSE 透传上游事件，每个事件写出后立即刷新，响应头含 `text/event-stream`、`no-cache` 与 `x-accel-buffering: no`；网关 MUST 自动请求上游返回 usage。流式超时按相邻 chunk 空闲时间判定，不设整体超时。

#### Scenario: 流式正常结束
- **WHEN** 流式调用上游正常完成
- **THEN** 客户端收到全部事件与结束标记，日志记录 token 用量

#### Scenario: 拿不到 usage
- **WHEN** 上游未返回 usage
- **THEN** 网关估算 token 并将日志标记为 `usage_estimated`

#### Scenario: 客户端中途断开
- **WHEN** 客户端在流式过程中断开连接
- **THEN** 上游请求被取消，日志状态记为「中断」

### Requirement: 重试与降级

重试与降级 SHALL 仅在向客户端发出首字节之前发生；Scene 版本配置了降级模型时，主模型失败后切换降级模型重试；流已开始后只能报错或标记中断。

#### Scenario: 首字节前失败触发降级
- **WHEN** 主模型在首字节前返回错误且配置了降级模型
- **THEN** 网关改用降级模型，日志标记 `fallback_used`

#### Scenario: 流已开始后失败
- **WHEN** 已向客户端写出数据后上游出错
- **THEN** 不再重试或降级，日志记录失败/中断

### Requirement: 凭证与请求安全

网关 MUST NOT 把客户端的 Authorization 转发给上游，而是替换为供应商凭证；日志中 MUST NOT 记录任何 Authorization；请求体大小 SHALL 有显式上限，超限返回 413。

#### Scenario: 上游使用供应商凭证
- **WHEN** 网关转发请求至上游
- **THEN** 上游收到的是供应商 Key 而非调用方的 API Key

#### Scenario: 请求体超限
- **WHEN** 请求体超过配置上限
- **THEN** 返回 413
