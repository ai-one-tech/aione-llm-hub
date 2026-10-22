## Purpose

提供管理端「场景测试」页面：完全通过对外 OpenAI 协议接口，以指定 API Key 测试 Scene 的效果与连通性，并将测试会话持久化、按操作人私有保存，便于复现与对比。

## ADDED Requirements

### Requirement: 先选 API Key 再发现场景

页面 SHALL 先让用户从当前工作空间的 API Key 中选择一个，再以该 Key 通过标准 OpenAI 协议的模型列表接口获取可调用的场景（model id 即 sceneCode）。场景下拉 MUST 仅来自该外部接口的返回，不得使用管理端的场景列表。未选 Key 时场景选择 SHALL 不可用。

#### Scenario: 选择 Key 后加载场景
- **WHEN** 用户选中一个状态正常的 API Key
- **THEN** 页面用该 Key 调用模型列表接口，下拉展示返回的 sceneCode

#### Scenario: Key 不可用
- **WHEN** 选中的 Key 已禁用、过期或无效，模型列表接口返回 401
- **THEN** 页面提示该 Key 不可用及网关返回的错误信息，场景下拉为空

#### Scenario: 切换 Key
- **WHEN** 用户切换到另一个 API Key
- **THEN** 已选场景与当前输入被清空并重新加载场景；已有会话历史不被删除

### Requirement: 调用走标准 OpenAI 协议

发送消息 SHALL 通过标准 OpenAI 聊天补全接口完成，`model` 为所选 sceneCode，鉴权为所选 Key 的 Bearer。页面 MUST NOT 绕过该对外接口直接调用内部服务。明文 API Key SHALL 仅存在于浏览器内存，不得写入本地存储或数据库。

#### Scenario: 非流式调用
- **WHEN** 用户关闭流式并发送
- **THEN** 页面展示完整回复，以及响应头中的 trace_id、耗时与 usage

#### Scenario: 流式调用
- **WHEN** 用户开启流式并发送
- **THEN** 回复内容逐步展示，并记录首 token 耗时与最终 usage

#### Scenario: 调用出错
- **WHEN** 网关返回 OpenAI 风格错误（如 403、404、429、5xx）
- **THEN** 页面展示错误类型、信息与返回的 trace_id，该条消息标记为失败

### Requirement: 三种输入模式

页面 SHALL 提供三种输入模式，对应网关的三种语义：
- 变量表单：按模型列表返回的变量定义生成表单，标注必填项与默认值，序列化为 JSON 对象作为用户消息；
- 原始 JSON：用户直接输入 JSON 对象，提交前校验其为合法 JSON 对象；
- 纯文本：用户输入文本，作为普通消息原样发送，不渲染场景模板。

#### Scenario: 变量表单
- **WHEN** 所选场景定义了变量，用户在表单中填写后发送
- **THEN** 以填写的变量构成 JSON 对象发送；未填且有默认值的变量不强制填写

#### Scenario: 必填变量缺失
- **WHEN** 场景有必填且无默认值的变量，用户未填写即发送
- **THEN** 页面在表单上提示缺失项并阻止发送

#### Scenario: JSON 不合法
- **WHEN** 用户在原始 JSON 模式输入非 JSON 对象的内容并发送
- **THEN** 页面提示格式错误并阻止发送

#### Scenario: 场景无变量
- **WHEN** 所选场景未定义变量
- **THEN** 变量表单模式显示"该场景无变量"，仍可发送（按场景模板与默认值渲染）

### Requirement: 调试与业务关联选项

页面 SHALL 支持 debug 开关与业务关联 ID（biz_id）输入。debug 开启时 MUST 展示网关回显的发给上游的请求参数（非流式为响应顶层字段，流式为首个数据事件），该回显不得被当作回复内容展示。

#### Scenario: 开启 debug
- **WHEN** 用户开启 debug 并发送
- **THEN** 页面在回复之外单独展示上游请求参数面板

#### Scenario: 展示上游原始响应
- **WHEN** 用户发送一次调用（无论是否开启 debug）
- **THEN** 页面另有「原始响应」面板：非流式为网关返回的响应体（不含 debug 字段），流式为按事件逐行的原始事件

#### Scenario: 携带 biz_id
- **WHEN** 用户填写 biz_id 并发送
- **THEN** 该值随请求发送，并保存到会话消息中

### Requirement: 调用日志联动

每条已发出且网关返回了 trace_id 的调用，页面 SHALL 展示 trace_id 并提供跳转到对应调用日志的入口。

#### Scenario: 跳转日志
- **WHEN** 用户点击某条消息的 trace_id 链接
- **THEN** 进入调用日志页并定位到该 trace_id 对应的记录

#### Scenario: 日志已被清理
- **WHEN** 对应调用日志已超过保留期被清理
- **THEN** 日志页提示未找到记录，测试会话中的消息内容仍保留

### Requirement: 测试会话持久化

系统 SHALL 将测试会话与其消息持久化到数据库。会话 SHALL 记录标题、所用 API Key 的 ID（不含明文）、sceneCode、输入模式与调用选项；消息 SHALL 记录角色、内容、状态、错误信息、trace_id、耗时、首 token 耗时、usage，以及 debug 回显（开启 debug 时）与上游原始响应（每次调用都有；单条超过上限时截断并标注）。用户 SHALL 能新建、查看、继续、重命名、删除会话。

#### Scenario: 发送后保存
- **WHEN** 一次调用完成（成功或失败）
- **THEN** 用户消息与结果消息被保存到当前会话；没有会话时自动新建并以首条输入生成标题

#### Scenario: 恢复历史会话
- **WHEN** 用户打开历史会话
- **THEN** 页面还原消息列表（含 debug 回显与原始响应）、场景与选项；继续发送时按会话记录的 `api_key_id` 重新获取 Key

#### Scenario: Key 已删除或禁用
- **WHEN** 历史会话所用 Key 已被删除或禁用
- **THEN** 历史内容仍可查看，发送被禁用并提示需重新选择 API Key

#### Scenario: 删除会话
- **WHEN** 用户删除会话
- **THEN** 会话及其全部消息不再可见

### Requirement: 会话按操作人私有

测试会话 SHALL 仅对其创建人可见、可操作；同一工作空间内的其他操作人 MUST NOT 在列表中看到、也不得通过 ID 读取或修改他人的会话。会话同时 SHALL 受工作空间隔离约束。

#### Scenario: 列表隔离
- **WHEN** 操作人 A 与 B 在同一工作空间各自创建会话
- **THEN** A 的列表只含 A 的会话，B 同理

#### Scenario: 越权访问
- **WHEN** 操作人 B 用 A 的会话 ID 读取、修改或删除
- **THEN** 系统按"不存在"处理，返回 404

#### Scenario: 跨工作空间
- **WHEN** 同一操作人切换到另一个工作空间
- **THEN** 只能看到该工作空间下自己创建的会话

### Requirement: 测试调用来源标记

页面发出的每次调用 SHALL 携带来源标记请求头 `X-Call-Source: playground`。

#### Scenario: 请求携带来源头
- **WHEN** 页面通过 OpenAI 接口发起任意调用（模型列表或聊天补全）
- **THEN** 请求头包含 `X-Call-Source: playground`
