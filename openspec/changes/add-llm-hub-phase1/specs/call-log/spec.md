## Purpose

记录每次网关调用以支持审计与问题定位，并按保留期自动清理；评测相关表结构在此预留但不对外提供功能。

## ADDED Requirements

### Requirement: 调用日志记录

系统 SHALL 为每次网关调用（成功、失败、中断）异步记录日志，内容包括 `traceId`、入口类型、`bizId`、Scene 与版本、模型、输入变量、渲染后的提示词、响应、prompt/completion token、状态、是否降级、是否估算 token、耗时。

#### Scenario: 成功调用有日志
- **WHEN** 一次调用成功完成
- **THEN** 能按其 `traceId` 查到包含变量与渲染后提示词的日志

#### Scenario: 失败与中断也记录
- **WHEN** 调用因上游错误失败或客户端中断
- **THEN** 同样产生日志并标明状态

#### Scenario: 日志不含鉴权信息
- **WHEN** 查看任一日志详情
- **THEN** 其中不含 Authorization 或完整 API Key

### Requirement: 异步有界投递

日志写入 SHALL 不阻塞请求：请求侧非阻塞投递到有界队列，后台批量入库；队列满时丢弃并计数；进程异常退出时队列内未落库的日志可能丢失（已知取舍）。优雅停机时 SHALL 尽力刷出队列。

#### Scenario: 队列满
- **WHEN** 队列已满时有新的日志事件
- **THEN** 请求不被阻塞，丢弃计数增加

#### Scenario: 优雅停机刷新
- **WHEN** 进程收到退出信号
- **THEN** 队列内日志在超时前被尽力写入数据库

### Requirement: 日志检索与详情

系统 SHALL 在当前工作空间内支持按时间范围、Scene、版本、模型、状态、入口类型、`traceId`、`bizId` 组合检索并分页，并提供日志详情。

#### Scenario: 组合检索
- **WHEN** 按 Scene 与状态=失败 与时间范围筛选
- **THEN** 仅返回同时满足条件的日志

#### Scenario: 跨空间不可见
- **WHEN** 在工作空间 A 检索
- **THEN** 不会出现工作空间 B 的日志

### Requirement: 保留期清理

调用日志表 SHALL 按时间分区；应用定时任务 MUST 提前创建未来分区，并物理删除超过 `LOG_RETENTION_DAYS`（默认 30）的分区。用量聚合数据不随日志清理。

#### Scenario: 过期分区被删除
- **WHEN** 某分区的数据全部早于保留期
- **THEN** 该分区被物理删除

#### Scenario: 未来分区已存在
- **WHEN** 当前时间接近分区边界
- **THEN** 下一周期的分区已提前创建，写入不会因缺少分区失败

### Requirement: 评测表结构预留

迁移 SHALL 预留评测相关表（评测集、评测集条目、评测任务、候选配置、回放结果），但一期不提供其业务接口。

#### Scenario: 迁移后表存在
- **WHEN** 执行全部迁移
- **THEN** 评测相关表已创建且不影响一期功能
