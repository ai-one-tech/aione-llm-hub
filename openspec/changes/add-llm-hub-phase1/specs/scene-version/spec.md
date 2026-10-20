## Purpose

以 Scene 作为一类 LLM 调用的配置载体，配置以不可变版本保存，支持生效切换、回滚与对比，使提示词与模型调优不改动业务代码。

## ADDED Requirements

### Requirement: Scene 管理

系统 SHALL 支持工作空间内 Scene 的增删改查；`sceneCode` 在同一工作空间内的未删除记录中唯一；删除为逻辑删除。

#### Scenario: 创建 Scene
- **WHEN** 在工作空间内提交唯一的 `sceneCode` 与名称
- **THEN** 系统创建 Scene，尚无生效版本

#### Scenario: sceneCode 重复
- **WHEN** 同一工作空间已存在相同 `sceneCode`
- **THEN** 系统返回 409

#### Scenario: 不同工作空间可同名
- **WHEN** 另一工作空间使用相同 `sceneCode`
- **THEN** 系统允许创建

### Requirement: 不可变版本

保存 Scene 配置 SHALL 生成新版本，版本号在 Scene 内递增；版本内容（提示词模板、变量定义、调用参数、模型、降级模型、超时、重试次数）一经创建 MUST NOT 被修改。

#### Scenario: 保存即新版本
- **WHEN** 对已有 3 个版本的 Scene 保存新配置
- **THEN** 生成版本号 4，原有版本内容不变

#### Scenario: 引用无效模型
- **WHEN** 新版本引用不存在或已停用的模型
- **THEN** 系统返回 400

### Requirement: 提示词模板与变量

提示词模板 SHALL 使用 `{{var}}` 占位符；变量定义声明名称、是否必填与可选默认值；保存版本时 MUST 校验模板中使用的变量均已声明。

#### Scenario: 未声明变量
- **WHEN** 模板包含未在变量定义中声明的 `{{name}}`
- **THEN** 保存失败并返回 400，指出变量名

### Requirement: 生效版本切换与回滚

系统 SHALL 支持将任一未归档版本设为生效版本，并记录操作人与时间；切换后新调用 MUST 立即使用新版本；回滚即切换到历史版本。

#### Scenario: 设为生效
- **WHEN** 登录账号将版本 3 设为生效
- **THEN** Scene 的生效版本为 3，且记录操作人与时间

#### Scenario: 即时生效
- **WHEN** 切换生效版本后立即发起调用
- **THEN** 该调用使用新版本

#### Scenario: 回滚
- **WHEN** 将生效版本从 4 切回 2
- **THEN** 后续调用使用版本 2

### Requirement: 版本归档与引用保护

被调用日志引用的版本 MUST 只能归档不能删除；归档版本不能被设为生效，当前生效版本不能被归档。

#### Scenario: 归档当前生效版本
- **WHEN** 尝试归档当前生效版本
- **THEN** 系统返回 409

### Requirement: 版本对比

系统 SHALL 提供任意两个版本的配置对比，列出提示词、模型、参数等差异字段。

#### Scenario: 对比两个版本
- **WHEN** 请求对比版本 2 与 4
- **THEN** 返回两者各字段值及是否不同
