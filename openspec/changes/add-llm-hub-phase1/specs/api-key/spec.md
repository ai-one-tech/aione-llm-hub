## Purpose

为调用方提供绑定工作空间的 API Key 凭证，支持过期、场景白名单与启停；工作空间由 Key 解析得出，调用方无法自行指定。

## ADDED Requirements

### Requirement: 生成 API Key

系统 SHALL 生成格式为 `gw_` 加随机串的 API Key，绑定当前工作空间，可设置过期时间与可调用场景白名单（为空表示不限制）。

#### Scenario: 创建 Key
- **WHEN** 登录账号在工作空间内创建 Key 并给出名称
- **THEN** 系统返回以 `gw_` 开头的 Key，状态为启用

#### Scenario: 随机性
- **WHEN** 连续创建两个 Key
- **THEN** 两者内容不同且不可由前者推断

### Requirement: 脱敏展示

列表接口 SHALL 仅返回脱敏后的 Key；详情接口 SHALL 返回完整 Key。日志与异常信息 MUST NOT 输出完整 Key。

#### Scenario: 列表脱敏
- **WHEN** 查询 Key 列表
- **THEN** 每个 Key 仅展示前缀与末尾若干字符，中间以掩码替代

#### Scenario: 详情返回完整值
- **WHEN** 登录账号查询某 Key 详情
- **THEN** 返回完整 Key

### Requirement: 启停、过期与删除

系统 SHALL 支持停用/启用 Key；已过期、已停用或已删除的 Key MUST 无法通过调用鉴权；停用与删除后 SHALL 即时生效（缓存主动失效）。删除为逻辑删除。

#### Scenario: 停用后调用被拒
- **WHEN** 某 Key 被停用后用于调用
- **THEN** 网关返回 401

#### Scenario: 过期后调用被拒
- **WHEN** Key 的过期时间已过
- **THEN** 网关返回 401

### Requirement: 调用鉴权与场景白名单

调用入口 SHALL 通过 `Authorization: Bearer <API Key>` 鉴权，并解析出工作空间与场景白名单；调用不在白名单内的场景时 MUST 被拒绝。

#### Scenario: Key 无效
- **WHEN** 请求缺少 Authorization 或 Key 不存在
- **THEN** 返回 401

#### Scenario: 场景不在白名单
- **WHEN** Key 配置了白名单且请求的 sceneCode 不在其中
- **THEN** 返回 403

### Requirement: 记录最近使用时间

系统 SHALL 记录 Key 的最近使用时间，且该记录 MUST NOT 阻塞调用热路径。

#### Scenario: 调用后更新
- **WHEN** Key 成功完成一次调用
- **THEN** 其 `last_used_at` 在短暂延迟内被更新
