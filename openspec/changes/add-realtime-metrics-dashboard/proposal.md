## Why

「用量统计」页目前只有按天聚合的历史数据（`/usage/trend`、`/usage/rank`，数据来自已落库的调用日志），看不到"此刻"的情况：当前有多少请求在跑、QPS 多少、错误率是否突然升高、哪个供应商/模型正在出问题。日志经 `CallLogWorker` 批量异步入库（最长 1s 延迟，队列满还会丢弃），且按天聚合，无法支撑实时观察与故障定位。

## What Changes

- 网关新增**进程内实时指标采集器**（内存、无外部依赖）：在 `Execute` / 嵌入调用路径上记录「进行中请求数（并发量）」，在调用结束时按秒/分钟桶累计调用数、失败数、token、延迟分布、首字延迟，并按工作空间 / 模型 / 供应商维度拆分。
- 新增管理端只读接口 `GET /api/admin/usage/realtime`，返回当前快照（并发、QPS、近 1/5/15 分钟窗口的调用数/错误率/延迟 P50·P95·P99/token 吞吐、近 60 分钟分钟级时间序列、供应商与模型实时状态、系统负载）。
- 新增独立页面「**实时监控**」（路由 `/realtime`，侧边栏「可观测」分组，位于「用量统计」之前），自动轮询（默认 5s，可暂停），展示：
  - 实时调用：当前并发、QPS、近 1/5/15 分钟调用次数、今日累计调用次数
  - 实时质量：近 5 分钟错误率、延迟 P50/P95/P99、首字延迟（流式）、降级（fallback）占比
  - 吞吐：输入/输出 token 每分钟
  - 近 60 分钟 QPS/错误率折线
  - 供应商/模型实时状态（并发、近 5 分钟调用、错误率、P95，异常高亮）
  - 「系统与框架」区（仅超级管理员可见），分四层：
    - 主机/容器：CPU 使用率、load average、内存与 swap、磁盘占用、网络收发速率（容器内优先读 cgroup 限额）
    - Go 运行时：goroutine 数、堆内存、GC 暂停与频率、文件描述符数、运行时长
    - HTTP 框架（gin）：进行中的 HTTP 请求数、网关/管理端两个路由组的 RPS、2xx/4xx/5xx 占比、请求耗时 P50/P95/P99、响应流量、panic 恢复次数
    - 下游依赖：数据库连接池（使用中/空闲/上限、等待连接次数与累计等待时长）、调用日志队列深度与丢弃数
  - 「性能瓶颈诊断」提示条：按规则判断是否存在瓶颈（CPU/内存吃紧、goroutine 持续增长、GC 暂停过长、连接池耗尽、日志队列积压、HTTP 5xx 升高），给出严重级别、触发指标、当前值与阈值；各阈值为系统设置项，可在「系统设置」页即时调整
- 「用量统计」页及其按天统计、排行行为**完全不变**，不嵌入实时内容。

## Capabilities

### New Capabilities
- `realtime-metrics`: 网关实时指标，以及主机/运行时/HTTP 框架/连接池负载与性能瓶颈诊断的采集口径、查询接口、阈值设置与独立「实时监控」页的展示行为。

### Modified Capabilities
<!-- 无：现有 specs 目录为空，历史统计行为不变 -->

## Impact

- 后端：`apps/server/internal/usecase/gateway/service.go`（Execute 与 embeddings 路径埋点）、新增 `infra/metrics`（内存聚合器、宿主/运行时采样、瓶颈诊断规则）、`usecase/admin`（realtime 用例）、`adapter/http/stats.go` + `router.go`（新路由；新增 gin 指标中间件，同时挂到管理端与 setup 的 gin 引擎需评估）；`worker.CallLogWorker` 暴露队列长度；`infra/db` 暴露连接池统计；`infra/config/settings.go` 与 `infra/runtimecfg` 新增诊断阈值设置项（即时生效）。
- 依赖：**新增 Go 依赖 `github.com/shirou/gopsutil/v4`**（已确认采用），用于跨平台读取 CPU/load/内存/磁盘/网络。
- 前端：新增 `apps/web/src/features/realtime/`（页面与各区块组件）与路由 `routes/_authenticated/realtime/`；`components/layout/data/sidebar-data.ts` 在「可观测」分组新增入口（全局页面搜索同步可搜到）；`features/dashboard/` 不改动；`api/client.ts` 与 `api/types.ts`（新接口与类型；`schema.d.ts` 由 swagger 重新生成）。
- 数据库：**无变更**，不新增表/迁移。
- 兼容性：纯新增接口与 UI；网关调用路径只增加原子计数/短临界区，不改变响应。
- 已知局限：指标为进程内内存数据，重启清零；多实例部署时仅反映当前实例（见 design.md）。
