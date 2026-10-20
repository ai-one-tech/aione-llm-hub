## Purpose

统计网关调用的 token 用量，按天聚合并长期保留，支撑管理端的趋势与排行看板；一期不做价格与成本。

## ADDED Requirements

### Requirement: 日聚合增量更新

每次调用产生日志事件时，系统 SHALL 按「日期、工作空间、Scene、版本、模型、API Key」维度增量累加调用次数与 prompt/completion/total token；聚合表 MUST NOT 随日志清理而删除。

#### Scenario: 同维度累加
- **WHEN** 同一天同一 Scene 版本与模型、同一 Key 连续两次调用
- **THEN** 聚合行的调用次数为 2，token 为两次之和

#### Scenario: 日志清理后聚合保留
- **WHEN** 对应日志分区已被清理
- **THEN** 聚合数据仍可查询

#### Scenario: 失败调用的计数
- **WHEN** 调用失败且无 token 返回
- **THEN** 调用次数计入，token 计 0

### Requirement: 用量查询

系统 SHALL 在当前工作空间内支持按日期范围查询趋势，并按 Scene、版本、模型、API Key 任一维度分组排行。

#### Scenario: 趋势查询
- **WHEN** 查询最近 7 天
- **THEN** 返回每日调用次数与 token 总量，无数据的日期补 0

#### Scenario: 按维度排行
- **WHEN** 按 Scene 维度查询
- **THEN** 返回各 Scene 的调用次数与 token，按 token 降序

#### Scenario: 工作空间隔离
- **WHEN** 在工作空间 A 查询
- **THEN** 结果不含其他工作空间的数据

### Requirement: 评测调用不计入

评测回放产生的调用 MUST NOT 计入线上用量统计（二期落地，此处作为约束）。

#### Scenario: 约束声明
- **WHEN** 后续实现评测回放
- **THEN** 其调用不写入 `usage_daily_stat`
