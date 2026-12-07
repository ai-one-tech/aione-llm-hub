# Spec Delta

## Purpose

定义 MCP 端点的协议行为，以及场景、LLM、调用日志、虚拟密钥四个模块通过 MCP 工具暴露的管理能力与错误约定。

## ADDED Requirements

### Requirement: MCP 协议支持
`/mcp` SHALL 以 Streamable HTTP 接收 JSON-RPC 2.0 的 POST 请求，支持 `initialize`、`ping`、`tools/list`、`tools/call`，并以 `application/json` 直接应答。通知类消息 MUST 返回 202 且无响应体；未知方法 MUST 返回 JSON-RPC `-32601`；非法 JSON MUST 返回 `-32700`；GET 请求 MUST 返回 405。

#### Scenario: 初始化握手
- **WHEN** 客户端发送 `initialize`
- **THEN** 返回服务端协议版本、能力（`tools`）与服务信息

#### Scenario: 未知工具
- **WHEN** 客户端调用不存在的工具名
- **THEN** 返回 JSON-RPC 参数错误，不执行任何操作

### Requirement: 工具错误约定
业务失败（参数非法、资源不存在、冲突、无权限）MUST 以 `isError: true` 的工具结果返回，并携带与管理端一致的可读错误信息；每个工具 MUST 声明 JSON Schema 输入，并以描述说明用途。

#### Scenario: 资源不存在
- **WHEN** 调用 `scene_get` 传入不存在的 ID
- **THEN** 返回 `isError: true` 与「不存在」类错误信息

### Requirement: 场景管理工具
系统 SHALL 提供场景工具：列表、详情、创建、更新、删除、复制；版本的列表、详情、创建、更新、对比、激活、归档；激活历史查询。各工具行为 MUST 与管理端同名操作一致，包含编码格式与唯一、场景类型创建后不可改、已归档版本不可修改或激活、当前生效版本不可归档等既有规则。

#### Scenario: 创建并激活版本
- **WHEN** 依次调用 `scene_create`、`scene_version_create`、`scene_version_activate`
- **THEN** 场景存在且该版本成为激活版本，网关按该版本调用

#### Scenario: 归档生效版本
- **WHEN** 对当前生效版本调用 `scene_version_archive`
- **THEN** 返回 `isError: true` 并提示先切换生效版本

### Requirement: LLM 管理工具
系统 SHALL 提供供应商工具（列表、详情、创建、更新、启停、删除、同步远端模型）与模型工具（列表、创建、更新、启停、删除、连通性测试）。供应商凭证 MUST 只写不读。被场景版本引用的模型只能停用不能删除，规则 MUST 与管理端一致。

#### Scenario: 创建供应商不回显凭证
- **WHEN** 调用 `provider_create` 提交 Base URL 与凭证
- **THEN** 创建成功，响应中不含凭证明文

#### Scenario: 删除被引用的模型
- **WHEN** 删除仍被场景版本引用的模型
- **THEN** 按管理端既有规则拒绝并返回 `isError: true`

### Requirement: 调用日志查询工具
系统 SHALL 提供只读的 `call_log_search` 与 `call_log_get`，检索条件与管理端一致（时间范围、场景、模型、虚拟密钥、状态、入口、来源、traceId、业务 ID、分页）。时间跨度与分页上限 MUST 沿用管理端限制；详情中过大的请求/响应正文 MUST 被截断并标明已截断。

#### Scenario: 按场景与状态检索
- **WHEN** 传入场景编码与状态 `error`
- **THEN** 仅返回当前工作空间内匹配的日志与总数

#### Scenario: 按 traceId 查看详情
- **WHEN** 调用 `call_log_get` 仅传入 `traceId`
- **THEN** 返回当前工作空间内该 traceId 最新一条日志的完整详情；命中多条时附带命中条数；未命中返回 `isError: true`

#### Scenario: id 与 traceId 必须二选一
- **WHEN** 调用 `call_log_get` 同时传入或都不传 `id` 与 `traceId`
- **THEN** 返回 `isError: true` 并提示必须且只能提供一个

#### Scenario: 跨度超限
- **WHEN** 传入超过 30 天的时间范围
- **THEN** 返回 `isError: true` 与管理端一致的提示

### Requirement: 虚拟密钥管理工具
系统 SHALL 提供虚拟密钥的列表、详情、创建、更新（名称、过期时间、场景白名单）、启停、删除工具。完整 Key MUST 仅在创建结果中返回一次，列表与详情 MUST 仅返回脱敏值。

#### Scenario: 创建密钥
- **WHEN** 调用 `api_key_create`
- **THEN** 结果含完整 Key，随后 `api_key_get` 仅返回脱敏值

#### Scenario: 停用即时生效
- **WHEN** 调用 `api_key_set_status` 停用某密钥
- **THEN** 该密钥随后调用网关返回鉴权失败

### Requirement: 数据隔离与审计
除工作空间类工具（见 `mcp-workspace-tools`）外，所有工具 MUST 仅作用于令牌所属工作空间；跨工作空间的资源 ID MUST 视为不存在。写操作的操作人 MUST 记为令牌所属用户，且每次工具调用 MUST 记录工具名、令牌 ID 与结果状态到服务日志（不含参数中的凭证）。

#### Scenario: 访问其他空间资源
- **WHEN** 用空间 A 的令牌读取空间 B 的场景 ID
- **THEN** 返回「不存在」，不泄露空间 B 数据
