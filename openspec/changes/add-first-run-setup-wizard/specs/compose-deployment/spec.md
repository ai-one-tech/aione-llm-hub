## Purpose

提供 docker-compose 一键部署：内置 PostgreSQL 与自动创建的应用账号、数据库及合理默认值，使用户无需准备数据库和命令行迁移，即可通过首次安装向导完成部署。

## ADDED Requirements

### Requirement: 零配置启动
示例 compose 文件 SHALL 支持在不提供任何环境变量（无 `.env` 文件）的情况下执行 `docker compose up -d` 成功启动，包含内置 PostgreSQL 服务与应用服务。启动后访问应用 SHALL 进入首次安装向导，且「本地数据库」选项可用。

#### Scenario: 无任何变量启动
- **WHEN** 用户复制示例 compose 文件后直接执行 `docker compose up -d`
- **THEN** 数据库与应用均启动成功，浏览器访问应用端口进入安装向导

#### Scenario: 应用等待数据库就绪
- **WHEN** 内置数据库尚未通过健康检查
- **THEN** 应用服务不会先于数据库启动

### Requirement: 内置数据库的账号与库自动创建
内置 PostgreSQL 在首次初始化数据目录时 SHALL 自动创建专用于应用的**非超级用户**账号，该账号不具备绕过行级安全的属性，并创建由该账号拥有的业务数据库。账号名、库名、密码 SHALL 有默认值且可通过环境变量覆盖。数据库端口 MUST NOT 默认映射到宿主机。数据 SHALL 存放在持久化卷中，数据库服务 SHALL 配置健康检查，且数据库主版本 SHALL 固定。

#### Scenario: 应用账号权限
- **WHEN** 内置数据库首次初始化完成
- **THEN** 应用账号存在且不是超级用户、不具备绕过行级安全的属性，业务数据库归该账号所有

#### Scenario: 数据持久化
- **WHEN** 用户停止并重新创建容器（不删除卷）
- **THEN** 数据库中的数据保留

#### Scenario: 不暴露数据库端口
- **WHEN** 使用默认配置启动
- **THEN** 宿主机上不暴露 PostgreSQL 的监听端口，仅应用服务可通过 compose 内部网络访问

#### Scenario: 覆盖默认密码
- **WHEN** 用户首次启动前通过环境变量设置了数据库密码
- **THEN** 应用账号使用该密码，应用与向导使用同一密码连接

### Requirement: 与安装向导「本地数据库」的对接
应用 SHALL 默认按 compose 内置 PostgreSQL 的默认账号、库名与密码连接「本地数据库」，无需部署方设置；compose 在部署方覆盖了账号/库名/密码时 SHALL 自动把对应的连接串传给应用（仅用于向导的「本地数据库」选项），并 MUST NOT 同时设置常规的数据库连接串，使应用以安装模式启动。连接信息 MUST NOT 被返回给浏览器。

#### Scenario: 向导选择本地数据库
- **WHEN** 用户在向导中选择「本地数据库」并完成安装
- **THEN** 应用使用内置数据库完成迁移与初始化，无需用户输入任何连接信息

### Requirement: 配置持久化卷
compose SHALL 为应用服务挂载可写的持久化卷以保存向导生成的设置文件，卷对应用运行用户可写。重新创建应用容器后 SHALL 保持已初始化状态，不再进入安装向导。

#### Scenario: 重建应用容器
- **WHEN** 向导完成后用户重新创建应用容器
- **THEN** 应用以正常模式启动，无需再次安装

### Requirement: 升级时自动迁移
示例 compose 文件 SHALL 为应用服务启用自动迁移，使用户升级镜像后无需手动执行迁移命令。

#### Scenario: 升级镜像
- **WHEN** 用户拉取新版本镜像并重新创建应用容器，新版本包含新的迁移
- **THEN** 应用启动时自动应用新增迁移并正常运行

### Requirement: HTTP 访问可用
示例 compose 文件 SHALL 在默认配置下保证通过纯 HTTP 访问时可以登录（会话 Cookie 不带 Secure 属性），并在文档与文件注释中说明启用 HTTPS 后应开启该属性。

#### Scenario: 纯 HTTP 登录
- **WHEN** 用户使用默认 compose 配置并通过 `http://<host>:40001` 登录
- **THEN** 登录成功且后续请求保持登录态

### Requirement: 示例文件移除过时配置
示例 compose 文件 MUST NOT 再要求 `DATABASE_URL`、`SESSION_SECRET`、`ADMIN_ACCOUNTS` 作为必填变量，也 MUST NOT 需要手工执行迁移服务才能启动。镜像随附的 `.env.prod` 与 `.env.uat` MUST NOT 含有占位数据库连接串或固定的会话签名密钥。

#### Scenario: 示例文件无必填变量
- **WHEN** 检查示例 compose 文件中的变量引用
- **THEN** 不存在使用 `:?` 强制要求用户必须设置的变量

#### Scenario: 镜像环境文件无固定密钥
- **WHEN** 检查随镜像发布的 `.env.prod` 与 `.env.uat`
- **THEN** 其中不含数据库连接串和会话签名密钥的取值
