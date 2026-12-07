# Tasks

## 1. 数据库与 sqlc

- [x] 1.1 新增迁移 `000025_model_billing`（up/down）：`model` 加 4 项单价（缓存两项可空），`call_log` 加 `cached_tokens`/`cache_write_tokens`/`cost` 与 4 项单价快照，`usage_daily_stat` 加 `cost`；验证：本地执行 up 再 down 再 up 均成功，既有集成测试通过
- [x] 1.2 更新 `queries/model.sql`（Create/UpdateModel 含单价）、`queries/call_log.sql`（SearchCallLogs 返回 cost）、`queries/usage.sql`（Trend/Rank 加 `sum(cost)`，Rank 加 sort 参数）并重新生成 sqlc；验证：`go build ./...` 通过

## 2. 后端：缓存 token 解析、费用计算与落库

- [x] 2.0 `port.Usage` 增加 `CachedTokens`/`CacheWriteTokens`；OpenAI 兼容（含流式、responses）与 Anthropic 适配器解析缓存 token，prompt 口径不变；验证：适配器单测覆盖有/无缓存字段、流式末帧 usage

- [x] 2.1 domain：Model 增加两个单价、`CallEvent`/`CallLogItem` 增加缓存 token、Cost 与四项单价快照，`UsagePoint`/`UsageRankItem` 增加 Cost，新增纯函数 `CalcCost`；验证：单测覆盖正常、缓存命中/创建、缓存单价为空回落输入价、缓存之和超过 prompt 截断、0 单价、0 token、6 位舍入
- [x] 2.2 `gateway/service.go` 与 `gateway/embeddings.go` 组装 CallEvent 时用实际模型计算 Cost 并带上缓存 token 与四项单价快照；验证：网关单测断言降级后按备用模型价计费且快照为备用模型单价
- [x] 2.3 `repository/calllog.go`：`insertCallLogSQL` 写缓存 token、cost 与单价快照，`usageVal`/`upsertUsageSQL` 累加 cost；验证：集成测试写入两条调用后聚合行 cost 为两者之和

## 3. 后端：模型接口与统计接口

- [x] 3.1 模型 usecase/repository/HTTP DTO 支持四项单价读写与校验（非负、≤4 位小数、≤1,000,000；缓存两项可 null）；验证：单测覆盖负数被拒、默认 0、null 回显、一致
- [x] 3.2 usage usecase/repository/HTTP：趋势、排行返回 cost，排行支持 `sort=token|cost`（白名单，非法值 400），日志列表返回 cost，详情返回 cost、缓存 token 与四项单价快照；验证：集成测试覆盖按费用排序与缺省排序不变
- [x] 3.3 更新 `adapter/http/docs/usage.md` 与模型接口文档；验证：文档中字段与实际响应一致

## 4. 前端

- [x] 4.1 `api/types.ts` 与 `api/client.ts` 增加字段与 `sort` 参数；`@/lib/format` 增加 `fmtCost`；验证：`tsc --noEmit` 通过，`fmtCost` 有单测
- [x] 4.2 `providers/model-dialog.tsx` 增加「计费」分组：输入、输出、缓存命中、缓存创建四项输入与校验（缓存两项留空占位「同输入价」），模型列表增加单价列（输入输出均为 0 显示"未定价"）；验证：组件测试覆盖保存回显与非法值提示
- [x] 4.3 `call-logs` 列表加费用列、详情展示费用、缓存 token 与当时四项单价；验证：渲染测试或手动页面检查
- [x] 4.4 `dashboard` 增加总费用卡片、每日费用趋势、排行表费用列与排序切换；验证：总费用等于趋势各日之和，浏览器手动核对

## 5. 集成验证

- [x] 5.1 端到端：给模型设价（含缓存价）→ 发起带缓存命中的调用 → 日志费用正确 → 用量页趋势/排行/总费用一致；调价后历史日志的费用与单价快照均不变；验证：`go test ./...`、`npm run lint`、`tsc --noEmit` 全部通过
- [x] 5.2 用 `EXPLAIN` 检查趋势/排行查询命中 `idx_usage_ws_date`，确认无需新增索引；验证：记录执行计划结论
