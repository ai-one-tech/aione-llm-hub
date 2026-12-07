## Why

平台目前只统计调用次数与 token 用量，无法回答"这次调用花了多少钱""哪个场景/模型/Key 最烧钱"。需要在模型上配置单价，并把费用落到每条调用日志和用量统计中，支撑成本核算与对账。

## What Changes

- 模型（model）新增 **4 项单价**（单位：元 / 百万 token）：输入、输出（必填语义，默认 0）、输入缓存命中、缓存创建（后两项可留空，留空表示与输入价相同）。在「编辑模型 / 新建模型」弹窗的「计费」区配置；0 / 全空视为未定价，费用记为 0。
- 网关解析上游 usage 中的**缓存命中 token**与**缓存创建 token**（OpenAI 兼容 `prompt_tokens_details.cached_tokens`、Anthropic `cache_read/creation_input_tokens`），随日志落库；`prompt_tokens` 口径不变（仍含缓存部分）。
- 调用日志（call_log）新增 token 明细 `cached_tokens`、`cache_write_tokens`，以及 `cost` 和**当时生效的 4 项单价快照**（`price_input`/`price_output`/`price_cache_hit`/`price_cache_write`，已解析回落后的实际价）；之后修改模型单价不影响历史日志，且每条日志的费用可由自带单价与 token 复核。
- 用量日聚合（usage_daily_stat）新增 `cost` 字段，随调用写入时累加；趋势、排行（场景 / 版本 / 模型 / API Key 四个维度）均返回费用，排行支持按费用排序。
- 前端：模型弹窗与模型列表展示/编辑单价；请求日志列表与详情展示单次费用；用量统计页新增总费用卡片、每日费用趋势、排行表费用列。
- 费用统计**不做实时扫描 call_log**，全部读 usage_daily_stat 预聚合；仅新增列，评估后无需新增索引（见 design）。
- 历史数据不回填：上线前的日志与聚合 cost 为 0。

## Capabilities

### New Capabilities
- `model-pricing`: 模型单价的配置、校验、展示，以及按 token 计算单次调用费用的规则（含日志中费用的固化与展示）。
- `usage-cost`: 用量统计中的费用聚合与展示（总费用、每日趋势、各维度排行及按费用排序）。

### Modified Capabilities
（无：`openspec/specs/` 下暂无既有能力 spec）

## 非目标（对照「模型价格」截图）

- **Batch（Batch File / Batch Chat）价格**：本网关不提供批量推理入口，无对应调用类型，暂不建模。
- **限时折扣 / 原价**：只配置当前实际价；折扣变化时直接改单价，历史由快照保证。
- **千 / 百万 token 单位切换**：库内与接口统一用「元/百万 token」；弹窗可后续加显示换算，本期不做。
- 显式缓存的「5 分钟 / 1 小时」等时长分档：本期只区分「缓存创建」一档单价。

## Impact

- 数据库：新迁移 `000025`：`model` 加 4 列，`call_log` 加 7 列（2 个缓存 token、cost、4 个单价快照），`usage_daily_stat` 加 1 列（除模型的两项缓存单价可空外均为 `NOT NULL DEFAULT 0`，PG11+ 元数据级变更，不重写表）。
- 后端：`queries/model.sql`、`queries/usage.sql`、`queries/call_log.sql` 及 sqlc 生成代码；`internal/adapter/repository/{model,calllog,usage}.go`；`domain` 的 Model / CallLogItem / UsagePoint / UsageRankItem；调用网关组装 CallEvent 处计算费用；HTTP DTO 与 `docs/usage.md`。
- 前端：`features/providers/model-dialog.tsx` 与模型列表、`features/call-logs`、`features/dashboard`，`api/types.ts`。
- API 兼容：仅新增字段，旧客户端不受影响；排行接口新增可选参数 `sort`（缺省仍按 token）。
