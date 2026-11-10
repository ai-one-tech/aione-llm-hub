## Context

动机与范围见 proposal.md。现状要点（已核对代码）：

- 网关调用统一经 `gateway.Service.Execute`（chat/responses/messages）与 `embeddings.go`；`Execute` 在解析出场景后用 `defer` 统一生成 `CallEvent`（含 `LatencyMS`、`Status`、`FallbackUsed`、token、`ModelID`、`WorkspaceID`）并交给 `port.CallRecorder`。
- 日志经 `worker.CallLogWorker` 有界 channel 批量入库，已有 `written/dropped/failed` 原子计数，但无队列长度。
- HTTP 层为 gin v1.12，`router.go` 中 `gin.New()` + `Recovery → requestID → accessLog`；`cmd/hub/main.go` 的 `http.Server` 仅配置 `ReadHeaderTimeout`。另有 `adapter/http/setup.go` 的首次安装向导使用独立 gin 引擎（不纳入指标）。
- 数据库为 pgx 连接池，`DB_MAX_CONNS` 默认 10，是高并发时最先可能饱和的资源。
- 系统设置已有机制：`infra/config/settings.go` 的设置注册表（hot / restart / readonly 分级、校验）与 `infra/runtimecfg.Runtime.Apply`（即时生效参数以 atomic 保存）。
- 历史统计走 DB（`usage/trend`、`usage/rank`），前端 `features/dashboard/index.tsx` 使用 TanStack Query + recharts；侧边栏由 `components/layout/data/sidebar-data.ts` 配置。
- 管理端路由：`wsAPI`（`requireWorkspace`）为工作空间作用域，`requireSuper()` 为超级管理员。
- 部署为单实例（docker-compose 无多副本、无 CPU/内存限制、无 Redis 依赖）。（假设：生产同为单实例。）

## Goals / Non-Goals

**Goals:**
- 秒级新鲜度的并发 / QPS / 错误率 / 延迟 / token 吞吐，按工作空间、供应商、模型拆分。
- 展示主机/容器、Go 运行时、gin HTTP 层、连接池与日志队列的负载，并给出可解释的瓶颈提示。
- 对网关热路径开销可忽略；采集永不影响调用结果。
- 不新增数据库表；仅新增一个 Go 依赖 gopsutil。

**Non-Goals:**
- 不做持久化与历史回放（历史仍由日志聚合提供）。
- 不做多实例聚合、告警通知、Prometheus 导出（可后续在同一采集器上扩展）。
- 不做 pprof / trace 级别的深度剖析，诊断仅给出"哪里可能是瓶颈"的规则化提示。
- 不改变现有 `usage/trend`、`usage/rank` 与「用量统计」页。
- 不引入 WebSocket/SSE 推送，先用轮询。

## Decisions

**1. 进程内内存聚合器（`infra/metrics`），而非查 DB 或引入 Prometheus**
- 采集器是一个独立组件，提供 `Begin(scope) → finish(result)`：开始时并发 +1，结束（`defer`）时 −1 并写入分钟桶。
- 备选：①直接查日志表近 N 分钟 —— 受 worker 1s 批量延迟、队列满丢弃影响，且每 5s 轮询给 DB 增加压力；②Prometheus/OTel —— 新依赖，且前端展示仍需另一套查询。内存方案实时、成本最低。

**2. 统计口径：分钟环形桶 × 60（保留 60 分钟）**
- 每个维度键（workspace、workspace+provider、workspace+model）持有 60 个分钟桶：calls、fails、interrupted、fallback、promptTokens、completionTokens、延迟直方图、首字延迟直方图、并发积分（用于平均并发）。窗口 1/5/15 分钟由最近 N 桶求和；QPS = 近 1 分钟调用数 / 60。
- 备选：保存原始样本求精确分位数 —— 内存无界；改用固定对数桶直方图（约 30 个桶，上限 ≈ 600s），分位数取桶上界插值，误差 < 约 10%，可接受于运营看板。
- 各维度使用 `sync.Mutex` 保护桶（临界区只做数组加法），并发计数用 `atomic`。键空间有界，闲置键在桶全部过期后惰性清理，键总数设上限（超限归并到 `other`）。

**3. 调用埋点位置：`Execute` 场景解析后 `Begin`，现有 `defer` 中结束**
- 复用已构建的 `CallEvent` 末态上报，与日志口径一致。embeddings 路径同样处理。
- 供应商维度：`ev` 增加不入库的 `ProviderID`，降级时以最终使用的 target 为准；首字延迟：流式路径在首个事件写出处记录 `FirstByteMS`（不入库）。
- 采集调用包 `recover`；`finish` 幂等（`sync.Once`），防止并发泄漏。

**4. HTTP 框架指标：gin 中间件，放在 `Recovery` 之后、`requestID` 之前，仅挂到主引擎**
- 中间件在 `c.Next()` 前后维护「进行中 HTTP 请求数」（atomic）、结束时按 `c.FullPath()`（路由模板，未匹配归 `unmatched`）、状态码类别、耗时、`c.Writer.Size()` 写入分钟桶；路由组归类：路径前缀 `/v1/` → gateway，`/api/admin/` → admin，其余 → other。
- panic 恢复次数：中间件用 defer 判断是否因 panic 退出（未走到 `c.Next()` 之后），计数并按 5xx 计，panic 继续上抛由 Recovery 处理，无需自定义 Recovery。
- 对 SSE 不做任何包装（不替换 ResponseWriter），避免破坏 Flush/流式；仅读取 `Writer.Size()/Status()`。
- 备选：在 `http.Server` 层用 `ConnState` 统计连接数 —— 拿不到路由与状态码，且需把采集器带到 `main.go` 的服务器创建处，收益有限，故不做。

**5. 主机/容器与运行时指标：后台采样 goroutine（每 5s）+ 只读缓存，采用 gopsutil**
- 采样内容：CPU 使用率（`cpu.Percent` 间隔采样）、`load.Avg`、`mem.VirtualMemory/SwapMemory`、`disk.Usage`（数据目录所在挂载）、`net.IOCounters` 差分得到速率；运行时：`runtime.NumGoroutine`、`runtime.ReadMemStats`（堆、GC 暂停环形缓冲、GC 次数）、`process.NumFDs`。
- 容器口径：检测 cgroup（v2 优先，其次 v1）的 `cpu.max` / `memory.max`；存在限额则以限额为分母，并在响应中标明 `basis: container|host`。检测失败回退宿主机并标明。
- 采样结果存入一个带最近 N 次（诊断用，至少 12 次=60s）的环形缓冲，API 只读缓存，请求不触发采样，因此 `ReadMemStats` 的 STW 开销由采样频率决定（5s 一次可接受）。
- 平台不支持的字段返回 null + `available=false`，不影响整体。
- 备选：直接读 `/proc` 与 cgroup —— 零依赖但仅 Linux，本地 macOS 开发无数据。已选定 gopsutil（新增依赖，已获用户确认）。

**6. 数据库连接池与日志队列**
- 连接池：`db` 包暴露 `pgxpool.Stat()` 的只读函数：`AcquiredConns/IdleConns/MaxConns/EmptyAcquireCount/AcquireCount/AcquireDuration`；等待次数与累计等待时长取其差分。`Stat()` 本身廉价，随采样一并读取。
- 日志队列：`CallLogWorker` 增加 `QueueLen()/QueueCap()`。

**7. 瓶颈诊断：纯函数规则引擎（`infra/metrics/diagnose`）**
- 输入：最近 N 次采样（主机/运行时/连接池/队列/HTTP 窗口）+ 阈值配置；输出：提示列表（规则 ID、级别、指标、当前值、阈值、建议）。规则表驱动，便于单测。
- 去抖：每条规则维护"连续越线次数/连续恢复次数"，3 次触发、3 次清除；严重级别：越线为警告，越线与 100% 的中点或持续超过 5 分钟为严重。
- "并发上升且 P95 同步上升"规则：比较最近 12 次采样的并发与 P95 的线性趋势，两者同向且增幅超过阈值才提示。
- 诊断状态保存在内存（随采样 goroutine 更新），API 读取当前结果。

**8. 阈值作为系统设置项（hot）**
- 在 `infra/config/settings.go` 注册表新增 hot 键（均为 int，百分比校验 1–100；毫秒/次数校验 >0）：`METRICS_ALERT_CPU_PCT`(85)、`METRICS_ALERT_MEM_PCT`(85)、`METRICS_ALERT_DB_POOL_PCT`(90)、`METRICS_ALERT_LOG_QUEUE_PCT`(80)、`METRICS_ALERT_GC_PAUSE_MS`(50)、`METRICS_ALERT_GOROUTINE_GROWTH_PCT`(50)、`METRICS_ALERT_HTTP_5XX_PCT`(5)、`METRICS_ABNORMAL_MIN_CALLS`(10)、`METRICS_ABNORMAL_ERR_PCT`(20)。
- `runtimecfg.Runtime` 以 atomic 保存并在 `Apply` 中更新；诊断引擎与供应商/模型异常判定每次读取当前值。
- 设置页按现有分组机制新增"监控诊断"分组，沿用 `system-settings` 的校验、覆盖文件与优先级规则，不另建机制。

**9. 接口：`GET /api/admin/usage/realtime`，放在 `wsAPI` 下**
- 单次返回全部快照，前端一次请求渲染全部。`system`（含 host、runtime、http、db、logQueue、diagnostics）仅当当前用户是超级管理员时填充，否则字段省略。
- `admin` 层新增 `RealtimeUsecase`（依赖 `port.MetricsReader`）；供应商/模型显示名在 usecase 里按 ID 批量解析，失败回退为 ID；"今日累计调用"查 DB 聚合并做 5s 缓存，避免轮询压 DB。
- 路由加 swagger 注释，前端 `schema.d.ts` 重新生成。

**10. 前端：独立页面 `features/realtime`，路由 `/realtime`**
- 新增 `routes/_authenticated/realtime/index.tsx` 与 `features/realtime/`（页面 + `overview-cards`、`trend-chart`、`provider-model-table`、`system-section`、`diagnostics-banner` 等区块组件）；`sidebar-data.ts` 在「可观测」分组、「用量统计」之前加入「实时监控」（图标取 lucide `Activity`）。
- `useQuery` + `refetchInterval: paused ? false : 5000`，`refetchIntervalInBackground: false`；离开页面时查询随组件卸载停止；`placeholderData: keepPreviousData` 保留旧数据；`queryKey` 含 workspaceId，切换空间自动重载；失败显示"连接异常"徽标不清空。
- 复用 recharts 与现有卡片样式；仅响应含 `system` 时渲染「系统与框架」区与诊断提示条，非超管不留占位。
- `features/dashboard/` 不改动，与「用量统计」不共享状态。

## Risks / Trade-offs

- [重启清零，多实例各自为政] → 界面明确展示运行时长/统计起点；多实例场景留作后续。
- [热路径锁竞争] → 临界区仅数组累加；按维度键分片锁；压测发现问题再改为每核分片。
- [直方图分位数有误差] → 误差上限写入文档；看板用途可接受。
- [指标与日志口径漂移] → 两者都从同一 `CallEvent` 末态取值，并用对账单测断言。
- [键空间膨胀] → 键仅来自已存在的工作空间/供应商/模型与路由模板；设键总数上限。
- [gin 中间件影响流式/增加开销] → 不包装 ResponseWriter；中间件仅做 atomic 与桶累加；基准测试验证。
- [容器 cgroup 口径误判] → 标明 `basis`；检测失败回退宿主机并显示。
- [规则误报/漏报] → 3 次连续采样去抖、阈值可配置；提示附带指标值与建议，便于人工判断，不做自动处置。
- [新增 gopsutil 依赖] → 已确认；其在部分受限容器中读取 `/proc` 可能失败，按字段降级为不可用。
- [`ReadMemStats` STW] → 只在后台 5s 采样中调用，请求路径不触发。
- [依赖 `add-system-settings` 已落地的设置机制] → 现有代码已包含 `infra/config/settings.go` 等，沿用其注册方式；若该变更尚未归档，不影响本变更的实现。

## Migration Plan

无 DB 迁移。新增 hot 设置项均有默认值，未配置时行为即为默认阈值；新增 Go 依赖需 `go mod tidy`。部署后新路由与页面即时可用，指标从启动时刻开始累计。回滚：回退版本即可，设置覆盖文件里多出的 `METRICS_*` 键按现有机制忽略未知键（实现时需验证）。

## Open Questions

- 刷新间隔（5s）暂用常量，后续按需再放入系统设置。
