# Spec Delta

## Purpose

定义通过 MCP 管理工作空间、成员与邀请的工具契约，以及这些工具按令牌用户在目标空间的角色跨空间授权的规则。

## ADDED Requirements

### Requirement: 工作空间工具
系统 SHALL 提供工作空间的列表、详情、创建、更新、删除工具，行为与管理端一致。列表 MUST 仅返回令牌用户可见的空间（超级管理员为全部）；创建 MUST 仅限超级管理员；更新与删除 MUST 要求用户在目标空间为管理员或超级管理员；详情要求用户可访问该空间。目标空间由参数 `workspaceId` 指定，不受令牌所属空间限制。

#### Scenario: 列出可见空间
- **WHEN** 普通用户的令牌调用 `workspace_list`
- **THEN** 仅返回该用户已加入的工作空间，含其在各空间的角色

#### Scenario: 非超管创建
- **WHEN** 非超级管理员的令牌调用 `workspace_create`
- **THEN** 返回 `isError: true` 与「仅超级管理员可操作」类提示，不创建

#### Scenario: 编码重复
- **WHEN** 超级管理员令牌创建与现有空间 code 相同的空间
- **THEN** 返回 `isError: true` 并提示 code 已存在

### Requirement: 成员工具
系统 SHALL 提供成员列表、调整成员角色（`admin`/`member`）、移除成员工具。列表要求用户可访问目标空间；调整与移除 MUST 要求用户在目标空间为管理员或超级管理员，并沿用既有规则：不能修改或移除自己、角色仅限 `admin`/`member`。

#### Scenario: 管理员调整角色
- **WHEN** 目标空间管理员的令牌调用 `workspace_member_set_role` 将他人设为 `admin`
- **THEN** 角色更新成功

#### Scenario: 普通成员越权
- **WHEN** 目标空间普通成员的令牌调用 `workspace_member_remove`
- **THEN** 返回 `isError: true`（无权限），成员不变

#### Scenario: 移除自己
- **WHEN** 令牌用户移除自己
- **THEN** 返回 `isError: true` 并提示不能移除自己

### Requirement: 邀请工具
系统 SHALL 提供邀请的列表、发送、重发、撤销工具，均 MUST 要求用户在目标空间为管理员或超级管理员。发送与重发 SHALL 复用管理端邀请逻辑（含邮件发送与邀请链接生成）。工具结果 MUST NOT 返回可直接用于注册的邀请令牌明文或完整邀请链接，仅返回邀请状态、邮箱、角色与过期信息。

#### Scenario: 发送邀请
- **WHEN** 管理员令牌调用 `workspace_invitation_create` 提交邮箱与角色 `member`
- **THEN** 创建待处理邀请并触发邀请邮件，结果不含邀请链接

#### Scenario: 已是成员
- **WHEN** 邀请的邮箱对应用户已是该空间成员
- **THEN** 返回 `isError: true` 并提示已是成员

### Requirement: 跨空间授权与审计
工作空间类工具的授权 MUST 以令牌用户在 `workspaceId` 指定空间的实时角色判定，且 MUST NOT 因令牌绑定了某个空间而放宽或收紧该判定；用户对目标空间无访问权时 MUST 表现为「不存在」。写操作 MUST 记入服务日志（工具名、令牌 ID、目标空间 ID、结果）。

#### Scenario: 无权访问的空间
- **WHEN** 令牌用户对 `workspaceId` 指定的空间无访问权并调用 `workspace_get`
- **THEN** 返回「不存在」类错误，不泄露该空间信息
