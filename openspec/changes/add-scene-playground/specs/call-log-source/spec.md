## Purpose

为调用日志增加调用来源标记，区分真实业务调用与管理端测试调用，使评测集等下游消费方可以排除测试数据，避免污染样本。

## ADDED Requirements

### Requirement: 调用来源记录

网关 SHALL 在调用日志中记录调用来源 `source`。请求头 `X-Call-Source` 值为 `playground` 时记为 `playground`，其余情况（含缺省、其他值）记为 `api`。存量日志 SHALL 视为 `api`。该标记不改变鉴权、计费、限流与调用结果。

#### Scenario: 测试调用
- **WHEN** 请求携带 `X-Call-Source: playground`
- **THEN** 产生的调用日志 `source` 为 `playground`

#### Scenario: 普通调用
- **WHEN** 请求未携带该请求头
- **THEN** 调用日志 `source` 为 `api`

#### Scenario: 未知取值
- **WHEN** 请求头为其他任意值
- **THEN** 按 `api` 记录，不报错

### Requirement: 调用日志展示与筛选

调用日志列表与详情 SHALL 返回并展示 `source`；来源为 `playground` 的记录 SHALL 带"测试"标识；列表 SHALL 支持按来源筛选。测试调用的日志 MUST 仍可在调用日志中查询。

#### Scenario: 筛选测试调用
- **WHEN** 用户在调用日志按来源选择"测试"
- **THEN** 仅返回 `source = playground` 的记录

#### Scenario: 默认列表
- **WHEN** 用户未指定来源筛选
- **THEN** 列表包含全部来源的记录

### Requirement: 评测集拉取排除测试调用

评测集从调用日志创建条目时（按筛选批量拉取、按日志 ID 添加、匹配数量预览），系统 SHALL 排除 `source = playground` 的日志。

#### Scenario: 批量拉取
- **WHEN** 用户按条件从调用日志批量创建评测条目，匹配范围内含测试调用
- **THEN** 测试调用不被计入匹配数量，也不会生成条目

#### Scenario: 按 ID 添加测试日志
- **WHEN** 用户指定的日志 ID 中包含测试调用
- **THEN** 请求被拒绝并提示测试调用不可加入评测集，不创建任何条目

### Requirement: 用量统计保持计入

测试调用 SHALL 仍计入用量统计与 token 消耗。

#### Scenario: 用量看板
- **WHEN** 产生测试调用
- **THEN** 用量看板的调用次数与 token 数包含该调用
