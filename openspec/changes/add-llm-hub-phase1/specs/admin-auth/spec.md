## Purpose

为管理后台提供账号密码登录与会话校验。账号由环境配置维护，不设用户表、不区分权限，所有账号可访问全部工作空间与平台级资源。

## ADDED Requirements

### Requirement: 账号密码登录

系统 SHALL 提供登录接口，使用 `ADMIN_ACCOUNTS` 中配置的用户名与密码哈希校验凭据，成功后签发会话。

#### Scenario: 登录成功
- **WHEN** 提交的用户名存在且密码与配置的哈希匹配
- **THEN** 系统返回成功并通过签名 Cookie 签发会话，响应体不包含密码或哈希

#### Scenario: 凭据错误
- **WHEN** 用户名不存在或密码不匹配
- **THEN** 系统返回 401，且不区分「用户不存在」与「密码错误」

### Requirement: 管理接口需要会话

除登录接口与健康检查外，所有 `/api/admin/**` 接口 MUST 校验会话，未登录或会话无效/过期时返回 401。

#### Scenario: 未登录访问管理接口
- **WHEN** 请求 `/api/admin/workspaces` 且未携带有效会话
- **THEN** 系统返回 401

#### Scenario: 会话被篡改
- **WHEN** 请求携带签名不匹配的会话
- **THEN** 系统返回 401

### Requirement: 登出与当前账号信息

系统 SHALL 提供登出接口使会话失效，并提供查询当前登录账号名的接口。

#### Scenario: 登出
- **WHEN** 已登录用户调用登出
- **THEN** 会话 Cookie 被清除，之后访问管理接口返回 401

#### Scenario: 查询当前账号
- **WHEN** 已登录用户请求当前账号信息
- **THEN** 系统返回其用户名

### Requirement: 操作人记录

系统 SHALL 在管理端产生的写操作中，将登录账号名记录为 `created_by`（及 Scene 版本切换的操作人）。

#### Scenario: 创建资源记录操作人
- **WHEN** 账号 `admin` 创建工作空间
- **THEN** 该记录的 `created_by` 为 `admin`

### Requirement: 账号配置启动校验

系统 SHALL 在启动时校验账号配置；账号配置缺失、不是合法 JSON 数组、或密码哈希无法识别时 MUST 启动失败。账号配置变更需重启生效。

#### Scenario: 缺失账号配置
- **WHEN** 未配置 `ADMIN_ACCOUNTS`
- **THEN** 进程启动失败并输出明确原因
