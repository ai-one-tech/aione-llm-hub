## 1. 调用指标采集器（infra/metrics）

- [x] 1.1 新增 `apps/server/internal/infra/metrics`：分钟环形桶（60 桶）、对数直方图、`Begin/finish`（幂等）并发计数；验证 `go test ./internal/infra/metrics/...` 覆盖桶滚动、过期清理、分位数 P50≤P95≤P99、finish 重复调用不重复回收
- [x] 1.2 实现窗口查询（1/5/15 分钟、QPS、错误率为空值处理、降级占比、60 点补零序列）；验证单元测试覆盖"无调用返回空值""中断不计入失败率""序列长度恒为 60"
- [x] 1.3 实现按 workspace / provider / model 维度键与键数上限（超限归并 `other`）；验证单测断言跨工作空间互不可见
- [x] 1.4 在 `port` 中定义 `MetricsReader` / `MetricsRecorder` 接口，采集器实现之；验证 `go build ./...` 通过

## 2. 网关调用埋点

- [x] 2.1 `domain.CallEvent` 增加不入库字段 `FirstByteMS`（供应商/模型归属由跟踪器 `SetTarget` 记录，无需 `ProviderID`），流式路径在首个事件写出处记录首字延迟；验证现有 `service_test.go` 仍通过并新增流式首字延迟断言
- [x] 2.2 在 `Service.Execute` 场景解析后 `Begin`，在现有 defer 中用 `ev` 末态上报（成功/失败/中断/降级/token），包 `recover`；验证单测：成功、失败、客户端中断、降级、panic 后并发均回到 0
- [x] 2.3 embeddings 路径同样埋点；验证 embeddings 单测中并发与调用计数正确
- [x] 2.4 验证指标与 `CallEvent` 口径一致：同一批调用下采集器的成功/失败数等于记录器收到的事件统计（新增对账单测）

## 3. gin HTTP 层指标

- [x] 3.1 新增 gin 指标中间件：进行中请求数、按路由组（gateway/admin/other）与 `FullPath()` 模板的 RPS、状态码类别、耗时分位数、响应字节；不包装 ResponseWriter；验证 handler 测试：动态路径参数归入同一模板、未匹配路由归 `unmatched`
- [x] 3.2 中间件内通过 defer 统计 panic 次数（panic 继续上抛由 Recovery 处理），被恢复请求按 5xx 计；验证单测触发 panic 后计数 +1 且响应 500
- [x] 3.3 在 `router.go` 主引擎注册中间件（位于 Recovery 之后）；验证流式（SSE）写出不受影响且请求被统计
- [x] 3.4 基准测试对比挂载前后 gin 请求开销；验证单请求额外开销在可忽略范围（实测每请求额外约 105ns、无新增内存分配）

## 4. 主机、运行时、连接池与日志队列

- [x] 4.1 `go get github.com/shirou/gopsutil/v4` 并 `go mod tidy`；验证 `go build ./...` 通过且 `go.mod` 仅新增该依赖及其传递依赖
- [x] 4.2 实现后台采样器（5s）：CPU、load、内存、swap、磁盘、网络速率、goroutine、堆、GC 暂停与次数、FD 数；字段不可用时返回空值并标记 `available=false`；验证单测使用可注入的假数据源覆盖"字段不可用不影响其他字段"
- [x] 4.3 实现 cgroup v2/v1 限额检测并标明 `basis`；验证单测用临时目录模拟 cgroup 文件，覆盖有限额、无限额、检测失败回退
- [x] 4.4 采样结果环形缓冲（≥12 次）与只读访问；验证请求路径不触发采样（单测断言读取不调用数据源）
- [x] 4.5 `db` 包暴露 `pgxpool.Stat()` 只读快照并计算等待次数/等待时长差分；验证单测覆盖差分计算
- [x] 4.6 `CallLogWorker` 增加 `QueueLen()/QueueCap()`；验证 worker 测试覆盖入队后长度变化

## 5. 瓶颈诊断与阈值设置

- [x] 5.1 在 `infra/config/settings.go` 注册 9 个 `METRICS_*` hot 设置项（默认值与范围校验见 design），并在 `runtimecfg.Runtime` 以 atomic 保存、`Apply` 更新；验证 `settings_test.go`/`runtime_test.go` 覆盖默认值、非法值（0、150）整体拒绝、修改即时生效
- [x] 5.2 设置页按设置项的 `group` 动态分组，新增"监控诊断"分组无需前端改动；验证后端设置列表测试断言分组/默认值/生效方式（已在 5.1 覆盖）
- [x] 5.3 实现规则引擎 `diagnose`（CPU、内存、goroutine 增长、GC 暂停、连接池、日志队列、HTTP 5xx、并发与 P95 同步上升），3 次连续越线触发、3 次连续恢复清除，警告/严重分级；验证表驱动单测：持续偏高触发、瞬时尖峰不触发、恢复后清除、无瓶颈返回空列表、严重级别判定
- [x] 5.4 供应商/模型"异常"判定改为读取 `METRICS_ABNORMAL_*` 设置；验证单测：样本不足不标异常，阈值调整后判定随之变化

## 6. 管理端接口

- [x] 6.1 新增 `admin.RealtimeUsecase`：组合调用指标快照、采样缓存、HTTP 指标、连接池/队列、诊断结果；批量解析供应商/模型显示名（失败回退 ID）；今日累计调用查 DB 并缓存 5s；验证用例单测覆盖显示名回退与缓存命中
- [x] 6.2 在 `adapter/http/stats.go` 新增 `GET /usage/realtime`，在 `router.go` 的 `wsAPI` 注册；`system` 仅超管返回，补 swagger 注释；验证 handler 测试：未登录 401、普通成员无 `system`、超管含 `system`
- [x] 6.3 在启动装配（`cmd/hub`）中创建采集器、采样器、诊断引擎并注入 Gateway、worker、db、Realtime 用例与 gin 中间件；验证服务启动后 `curl` 该接口返回结构完整的 JSON
- [x] 6.4 重新生成 swagger 与前端 `api/schema.d.ts`（`make swag`、`make gen-client`）；验证 `schema.d.ts` 含 realtime 类型且 `pnpm tsc --noEmit` 通过

## 7. 前端「实时监控」页面

- [x] 7.1 `api/client.ts` 与 `api/types.ts` 增加 `usageApi.realtime` 及类型；验证 `pnpm tsc --noEmit` 通过
- [x] 7.2 新增路由 `routes/_authenticated/realtime/index.tsx` 与 `features/realtime/index.tsx` 页面骨架，`sidebar-data.ts` 在「可观测」分组、「用量统计」之前加入「实时监控」；验证侧边栏出现入口、点击进入页面，全局页面搜索输入"实时"可搜到，`features/dashboard` 无改动（`git diff` 确认）
- [x] 7.3 指标卡区块（并发、QPS、1/5/15 分钟调用、今日累计、错误率、P50/P95/P99、token 吞吐、降级占比），空值显示"—"，无调用显示空状态；验证组件测试覆盖空数据与有数据渲染
- [x] 7.4 近 60 分钟趋势图（QPS + 错误率）与供应商/模型状态表（异常行高亮、供应商/模型切换）；验证组件测试覆盖异常高亮
- [x] 7.5 「系统与框架」区（主机/容器含 `basis` 标注、Go 运行时、HTTP 框架按路由组、连接池与日志队列）与顶部瓶颈提示条（按严重级别排序，无提示显示"运行正常"）；验证有/无 `system` 两种渲染，非超管不留占位
- [x] 7.6 轮询控制：默认 5s、暂停/恢复、后台标签页暂停、离开页面停止、切换工作空间立即重载、失败保留旧数据并提示"连接异常"、显示最后更新时间与运行时长；验证测试使用 fake timers 断言上述行为

## 8. 整体验证

- [ ] 8.1 本地启动服务，使用脚本对网关并发发起流式/非流式调用（含失败与中断），在实时监控页确认并发、QPS、错误率、供应商/模型状态变化，调用结束后并发归零
- [ ] 8.2 人为制造瓶颈（如把 `DB_MAX_CONNS` 调小后压测、或把 CPU 阈值调低到 1%），确认瓶颈提示在约 15 秒内出现、调回后消失；验证设置页修改阈值无需重启即生效
- [x] 8.3 跑后端 `go test ./...`、`go vet ./...`：新增/相关测试全部通过，仅剩 4 个与本变更无关的既有失败（`pkg/mask TestDatabaseURL`、`TestCapRaw`、`TestListMasksSensitive`、`TestUpdateSensitive`，干净 HEAD 同样失败）；前端 `tsc`/`eslint`（realtime 范围）通过，`features/dashboard` 无改动
