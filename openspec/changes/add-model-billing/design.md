# Design

## Context

动机与范围见 proposal.md。现状（已核对代码）：

- `call_log` 按 `created_at` 日分区，有保留期、旧分区会被物理删除；索引为 `(workspace_id, created_at DESC)`、`(workspace_id, scene_id, created_at DESC)` 等。
- `usage_daily_stat` 是长期保留的日聚合，主键 `(stat_date, workspace_id, scene_id, version_id, model_id, api_key_id)`，另有 `idx_usage_ws_date (workspace_id, stat_date)`。`WriteBatch` 在同一事务内写日志并 upsert 聚合（同批先内存合并）。
- 趋势 `UsageTrend` 与排行 `UsageRank`（scene/version/model/apiKey 四维）都只读 `usage_daily_stat`，不扫日志——这正是费用统计要复用的路径。
- 上游 usage 解析现状：`port.Usage` 只有 prompt/completion/total；Anthropic 适配器已读取 `cache_read/creation_input_tokens` 但并入 `prompt_tokens`（含缓存口径，与 OpenAI 一致），OpenAI 兼容侧 `prompt_tokens_details.cached_tokens` 仅在响应透传处出现，未进入日志。因此要按缓存计价，必须先把这两类 token 带出来。
- `model` 表为工作空间级，已有 `default_params`（迁移 000024）；`CallEvent` 在 `gateway/service.go` 与 `gateway/embeddings.go` 两处组装，日志里的 `model_id` 是实际承接调用的模型。

## Goals / Non-Goals

**Goals:**
- 单价配置 → 写日志时计算并固化 → 聚合累加 → 查询展示，全链路只新增列与字段，向后兼容。
- 费用查询成本与现有 token 统计相同（读预聚合，无新索引）。

**Non-Goals:**
- 不做多币种、阶梯价、Batch 价、限时折扣/原价展示、缓存时长分档、按次/按图计费、预算/告警/账单导出。
- 不回填历史数据；不提供价格生效时间的历史版本表。
- 不在请求日志上新增按费用筛选/排序（需要时再评估索引）。

## Decisions

1. **单价存 `model` 表四列**：`price_input`、`price_output` 为 `NUMERIC(12,4) NOT NULL DEFAULT 0`；`price_cache_hit`、`price_cache_write` 为 `NUMERIC(12,4) NULL`，NULL 表示回落到输入价（避免「未配置」被误当成免费缓存）。单位元/百万 token。备选：独立价格表（带生效期）——可追溯调价但复杂度高；因费用与单价在写入时快照，历史已由日志自身保证，故不需要。输入、输出同为 0 视为未定价。

2. **缓存 token 进入 usage**：`port.Usage` 新增 `CachedTokens`、`CacheWriteTokens`；OpenAI 兼容适配器解析 `prompt_tokens_details.cached_tokens`（及部分兼容厂商的 `cache_creation_input_tokens`），Anthropic 适配器把已读取的 cache_read/creation 分别带出（`prompt_tokens` 口径不变）；流式与 responses 路径同样处理。上游不返回则为 0。

3. **费用与单价快照在网关组装 CallEvent 时计算**：`CallEvent` 新增 `CachedTokens`、`CacheWriteTokens`、`Cost` 与四项实际单价（缓存单价为 NULL 时先解析为输入价再快照）。此处已持有实际模型对象（含降级后的备用模型），无需写入阶段再查库。计算在 domain 层纯函数 `CalcCost(model, usage)`：`(prompt−hit−write)×in + hit×hitPrice + write×writePrice + completion×out`，缓存 token 之和超过 prompt 时按 prompt 截断以免出现负数。备选：`WriteBatch` 内按 model_id 查价——多一次查询且批内价格可能与调用时刻不一致，弃用。embeddings 路径同样走该函数（仅 prompt token）。

4. **日志落库**：`call_log` 新增 `cached_tokens`、`cache_write_tokens INT NOT NULL DEFAULT 0`，`price_input/price_output/price_cache_hit/price_cache_write NUMERIC(12,4) NOT NULL DEFAULT 0`（均为已解析的实际价）与 `cost NUMERIC(20,6) NOT NULL DEFAULT 0`。快照使日志自包含、可复核，调价、模型删除或误改都不影响历史。聚合表只存 `cost`：不新增缓存 token 聚合列（本期用量页不展示缓存命中率；需要时再加），且同一聚合行可能跨多个价格。多出的列相对 input/output JSONB 可忽略。

5. **金额类型**：库内 `NUMERIC(20,6)`，Go 侧 `float64` 且计算后四舍五入到 6 位。单笔误差远小于 1e-6 元；聚合在库里用 NUMERIC 求和，不累积浮点误差。备选：引入 decimal 库或整数微元——新增依赖/可读性差，不值得。API 以 JSON number 返回。

6. **聚合表加 `cost NUMERIC(20,6) NOT NULL DEFAULT 0`**，`upsertUsageSQL` 的 `ON CONFLICT` 中累加；`usageVal` 增加 cost 合并。趋势与排行 SQL 增加 `sum(cost)`；排行新增 `@sort` 参数（`token` | `cost`），用 `CASE` 在 `ORDER BY` 中切换，白名单校验，默认 token 保持兼容。

7. **索引评估（需求点）**：
   - 费用统计读 `usage_daily_stat`，查询模式 `workspace_id + stat_date 范围`，已命中 `idx_usage_ws_date`；每个工作空间每天行数 ≤ 场景版本×模型×Key 组合，规模小（年 366 天上限）。`sum(cost)` 只是多聚合一列，**无需新增索引**。
   - 排行按 `sum(...) ORDER BY` 是聚合后排序，索引无法加速，数据量小可接受。
   - 请求日志列表只展示 `cost` 列，不新增过滤，沿用 `idx_call_log_ws_time`；因此 `call_log` **不加索引**（加列到分区表也不会增加写放大的索引维护）。
   - 明确拒绝"实时扫描 call_log 求和"：受保留期影响、跨分区扫描代价随日志量线性增长。
   - 若后续要"按费用筛选日志"，再单独评估 `(workspace_id, created_at) WHERE cost > 0` 之类部分索引。

8. **迁移**：一个迁移 000025，`ALTER TABLE ... ADD COLUMN ... NOT NULL DEFAULT 0`。PG11+ 常量默认值为元数据变更，不重写表；对分区父表 `call_log` 加列会级联到已有分区与后续新分区。down 迁移 DROP 这些列。

9. **前端**：`model-dialog.tsx` 在「上下文长度」后增加「计费」分组：输入、输出、缓存命中、缓存创建四个数值输入（元/百万 token；缓存两项留空占位提示「同输入价」），zod 校验非负、≤4 位小数；模型列表加单价列；日志列表加费用列，详情页展示费用、缓存 token 与当时的四项单价；用量页加"总费用"卡片、趋势加费用折线（双轴或单独图）、排行表加费用列与"按 token / 按费用"排序切换。金额统一格式化（<0.01 显示到 4–6 位小数），在 `@/lib/format` 增加 `fmtCost`。

## Risks / Trade-offs

- [调价后历史不变，与"按当前价重算"期望不符] → 在 UI 单价输入处提示"仅对之后的调用生效"。
- [估算 token 导致费用不准] → 日志保留 `usage_estimated` 标记，列表费用旁沿用 ≈ 提示。
- [不同厂商缓存口径不一（prompt 是否含缓存 token）] → 统一按「prompt 含缓存」口径，适配器负责归一，并有单测覆盖 OpenAI 与 Anthropic；缓存 token 之和超过 prompt 时截断。
- [未配置单价的模型费用为 0，易被误读为免费] → 模型列表对 0 单价显示"未定价"；用量页提示。
- [上线前数据 cost=0，历史区间总费用偏低] → 在页面/文档说明统计自上线日起；不做回填。
- [float64 与 NUMERIC 往返] → 以 6 位小数舍入，单测覆盖边界。

## Migration Plan

1. 部署迁移 000025（秒级完成；新增列对分区表为元数据变更）与新版服务；新旧版本同时运行也安全（旧版不写 cost，走默认 0）。
2. 管理员为模型配置单价后，从该时刻起的调用产生费用。
3. 回滚：回退服务版本即可；新列可保留，必要时执行 down 迁移删除。
