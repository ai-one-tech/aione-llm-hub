## Purpose

平台级管理上游模型供应商与模型，所有工作空间共用，所有登录账号均可维护；屏蔽协议差异供网关统一调用。

## ADDED Requirements

### Requirement: 供应商管理

系统 SHALL 支持供应商的增删改查与停用；供应商包含名称、类型（`openai_compatible` 或 `anthropic`）、接入地址、凭证与状态。供应商为平台级，无工作空间归属。

#### Scenario: 创建供应商
- **WHEN** 登录账号提交名称、类型、接入地址与凭证
- **THEN** 系统创建供应商

#### Scenario: 凭证脱敏
- **WHEN** 查询供应商列表或详情
- **THEN** 凭证不以明文返回，仅展示是否已设置及脱敏值

#### Scenario: 类型非法
- **WHEN** 提交不支持的供应商类型
- **THEN** 系统返回 400

### Requirement: 模型注册

系统 SHALL 支持在供应商下注册模型，包含上游模型标识、展示名、上下文长度、能力标签与状态；模型预留 `task_type`，一期仅允许 `chat`。

#### Scenario: 注册模型
- **WHEN** 在已启用供应商下提交模型信息
- **THEN** 系统创建模型，`task_type` 为 `chat`

#### Scenario: 停用供应商后不可用于新版本
- **WHEN** 供应商或模型已停用
- **THEN** 新建 Scene 版本时不能选择该模型

### Requirement: 引用保护

被 Scene 版本引用的模型 MUST 只能停用而不能删除；被模型引用的供应商同理。

#### Scenario: 删除被引用模型
- **WHEN** 尝试删除已被 Scene 版本引用的模型
- **THEN** 系统返回 409 并提示改为停用

#### Scenario: 已停用模型的既有版本
- **WHEN** 某模型被停用而仍有生效版本引用它
- **THEN** 既有调用保持可用不被强制中断，管理端提示该版本引用了停用模型

### Requirement: 协议适配

系统 SHALL 对内统一使用 OpenAI 格式；OpenAI 兼容类型直接透传，Anthropic 类型由适配器完成请求与（流式）响应的双向转换。

#### Scenario: Anthropic 响应统一为 OpenAI 格式
- **WHEN** 通过 Anthropic 类型供应商完成调用
- **THEN** 调用方收到 OpenAI chat completion 格式的响应
