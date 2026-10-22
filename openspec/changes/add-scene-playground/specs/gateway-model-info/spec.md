## Purpose

让调用方通过标准模型列表与检索接口获知场景的描述与输入变量定义，无需访问管理端即可构造合法的调用输入。

## ADDED Requirements

### Requirement: 模型列表与检索返回场景变量信息

`GET /v1/models` 的每一项以及 `GET /v1/models/{model}`（`model` 为 sceneCode）SHALL 在保留 OpenAI 标准字段（`id`、`object`、`created`、`owned_by`）的同时，额外返回 `description`（场景名称与描述合并为「名称 - 描述」，描述为空时仅为名称）与 `variables`（该场景当前生效版本的变量定义数组）。每个变量 SHALL 包含 `name`、`required`、`description`，有默认值时包含 `default`。无变量的场景 `variables` MUST 为空数组。

#### Scenario: 列表一次带出全部变量
- **WHEN** 持有有效 Key 的调用方请求模型列表
- **THEN** 每个场景项都包含 `description` 与 `variables`，调用方无需再逐个检索

#### Scenario: 列表遵循白名单
- **WHEN** Key 设置了场景白名单
- **THEN** 列表只含白名单内且有生效版本的场景及其变量

#### Scenario: 名称与描述合并
- **WHEN** 场景名称为「问候场景」、描述为「向用户打招呼」
- **THEN** `description` 为「问候场景 - 向用户打招呼」；描述为空时为「问候场景」

#### Scenario: 有变量的场景
- **WHEN** 持有有效 Key 的调用方检索一个定义了变量的场景
- **THEN** 响应包含标准字段，且 `variables` 列出各变量的名称、是否必填、默认值与说明

#### Scenario: 无变量的场景
- **WHEN** 检索一个未定义变量的场景
- **THEN** `variables` 为空数组

#### Scenario: 反映生效版本
- **WHEN** 场景的生效版本被切换到另一个变量定义不同的版本
- **THEN** 之后的检索返回新生效版本的变量定义

### Requirement: 检索的鉴权与可见性

模型检索 SHALL 沿用现有鉴权与白名单规则：Key 无效返回 401；场景不存在、无生效版本或不在该 Key 白名单内，一律返回 404，且不泄露其变量信息。

#### Scenario: 不在白名单
- **WHEN** Key 的场景白名单不含所检索的场景
- **THEN** 返回 404，响应中不含任何变量信息

#### Scenario: 无生效版本
- **WHEN** 场景尚无生效版本
- **THEN** 返回 404

#### Scenario: 兼容标准客户端
- **WHEN** 标准 OpenAI SDK 检索该模型
- **THEN** 请求成功，额外字段不影响其对标准字段的解析
