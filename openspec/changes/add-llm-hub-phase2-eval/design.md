## Context

动机与范围见 proposal.md。与方案相关的现状约束：

- 一期已落地：`eval_dataset / eval_dataset_item / eval_task / eval_candidate / eval_run_result` 五张表（迁移 000007，含 RLS 策略，`eval_run_result` 对任务/候选 `ON DELETE CASCADE`），但无业务代码；`usecase/eval/` 为空目录。
- Scene 版本在**应用层**保证不可变（保存即新增，迁移 000010 已去掉触发器）；`SceneUsecase.CreateVersion / Activate` 可直接复用于“发布”。
- 网关 `gateway.Service.Execute` 与鉴权（API Key）、日志 Sink、用量绑定在一起，不适合直接用于回放；但 `buildBody`（合并模型与参数）、`domain.RenderLenient`（渲染）、`port.ProviderFactory/Provider` 可复用。网关渲染对变量**宽松**（缺失用默认值或空串），不再报 400。
- 一期有 RLS 与 `app_rls_bypass()`，后台 worker（日志写入、分区）已有绕过 RLS 的先例；评测 worker 同样需要跨工作空间扫描任务。
- 日志表按时间分区、`input` 为 `{variables, renderedMessages}`；日志有 30 天保留期，评测集不得依赖日志本体。
- 单实例为主，但设计需允许多实例不重复执行同一任务。

## Goals / Non-Goals

**Goals:**

- 评测回放与线上网关**完全隔离**（不写日志/用量），同时复用“渲染 + 构造上游请求 + Provider 调用”的同一份实现，避免口径漂移。
- 任务状态、进度、结果全部落库；进程重启或实例切换后可无重复调用地续跑。
- 评分可插拔（规则 / LLM 评审 / 人工），报告口径明确可复算。
- 成本可控：创建前预估、硬上限、并发受控。

**Non-Goals:**

- 不做流式回放（评测只用非流式，拿完整输出即可）。
- 不做评测结果的灰度/自动发布，发布始终由人触发。
- 不做价格与成本换算（只统计 token，沿一期口径）。
- 不引入消息队列、分布式调度框架或 Redis；任务调度基于 PostgreSQL。
- 不做 Excel 异步导入（条数上限内同步处理）。

## Decisions

### D1：独立“评测执行器”，不经网关 HTTP / 不走 `gateway.Service.Execute`

`usecase/eval` 新增 `Replayer`，直接依赖 `port.ProviderFactory` 与模型/供应商解析端口。渲染使用 `domain.RenderLenient`，构造请求体复用网关的 `buildBody`（抽出导出函数 `gateway.BuildUpstreamBody`，网关原 `buildBody` 改为调用它，行为不变）；调用只用 `Provider.Invoke`（非流式），超时/重试/降级读候选快照里的 `timeout_ms / retry_times / fallback_model_id`，重试与降级判定复用一期 `UpstreamError.Retryable()` 逻辑（抽出为小函数供两处使用）。

- 备选 A：构造合成 API Key 走 `gateway.Service.Execute` + 空 Sink。否决：需要给 Execute 加“不记日志”开关，污染热路径；且 Key 白名单/缓存与评测无关。
- 备选 B：评测通过本机 HTTP 回调 `/v1/chat/completions`。否决：多一跳、要造 Key、日志必然写入。

### D2：候选配置“快照化”，与 Scene 版本解耦

`eval_candidate.config` 保存**解析完的完整配置**（`messages`、`variables`、`params`、`model_id`、`fallback_model_id`、`timeout_ms`、`retry_times`）。候选来源有两种：①指定已有版本 → 展开其内容写入快照并回填 `scene_version_id`；②在基线之上覆盖 → 合并后写入快照，`scene_version_id` 为空。回放永远只读快照，任务创建后即使 Scene/模型被修改，结果仍可复现。基线同理（`kind='baseline'`，默认取当前生效版本并固化 `scene_version_id`）。

- 备选：候选只存“版本 ID + 覆盖补丁”，回放时现算。否决：模型被停用或版本被归档后无法复现，补丁合并规则也要在多处维护。

### D3：任务调度 = PostgreSQL 租约 + 心跳，不用内存队列

`eval_task` 增加 `locked_by TEXT`、`heartbeat_at TIMESTAMPTZ`、`started_at`、`finished_at`、`published_*` 等。

- “启动”接口将 `pending → running`（CAS 更新）并清空租约。
- `EvalScheduler`（`infra/worker`，每 5s 一轮）用 `UPDATE ... WHERE status='running' AND (heartbeat_at IS NULL OR heartbeat_at < now() - 30s) ... FOR UPDATE SKIP LOCKED RETURNING` 抢占任务，写入 `locked_by=<instanceID>`；执行期间每 10s 刷新心跳，同时读取任务当前状态，若被置为 `cancelled` 则取消 ctx。
- 进程崩溃后心跳过期（≤30s）即被本实例或其他实例接管 → 满足“重启可恢复、多实例不重复”。单实例最多同时执行 `2` 个任务。
- 调度器使用 `app_rls_bypass`（与日志 worker 一致）；任务内部访问数据时按任务的 `workspace_id` 设置工作空间上下文，保持隔离。
- 备选：内存 channel + 启动时扫表。否决：多实例会重复，且取消/心跳语义要自己造。

### D4：结果幂等 —— 断点续跑靠唯一键，而非预置待办行

新增唯一索引 `(task_id, candidate_id, item_id)` 于 `eval_run_result`。任务总工作量 = 条目数 × 配置数（基线 + 各候选）；执行时先查已存在的 `(candidate_id, item_id)` 集合并跳过；每个单元（回放 + 自动评分，含 LLM 评审调用）完成后**一次性 `INSERT ... ON CONFLICT DO NOTHING`**；写入前在同一事务内对任务行加共享锁（`FOR SHARE`，仅限 `status='running'`），与取消/删除互斥，保证取消或删除之后不再落结果。崩溃时最多重做进行中的少量单元，不会重复落结果。`done_count` 以结果行数为准（接管时按 `COUNT(*)` 校正）。

### D5：基线复用来源日志

条目带 `source_log_id`，且基线 `scene_version_id` 非空时：按 id 查日志（需要时用条目 `created_at` 无法裁剪分区，直接按主键跨分区查，保留期内分区数有限，可接受），当 `scene_version_id` 相同、`status='success'` 时复用其 `response` 与 token，结果标记 `reused_log_id`。因版本不可变，版本 ID 相同即配置一致。日志已清理或版本不一致则重跑。复用的结果同样参与自动评分（评分与回放解耦）。

### D6：评分器策略接口

```go
type Scorer interface {
    Name() string
    Score(ctx context.Context, in ScoreInput) (ScoreOutput, error) // 0~100，附 detail
}
```

- `RuleScorer`：按任务 `config.rules` 逐条规则（`json_valid`、`required_fields`、`regex`、`equals_expected`、`contains_expected`）判定；全部规则通过得 100，否则按通过比例；任一**格式类规则**（json_valid / required_fields）不通过则 `format_ok=false`。无期望输出时匹配类规则跳过。
- `LLMJudgeScorer`：使用 `config.judge.model_id` 与评审提示词模板（占位符 `{{input}} {{output}} {{expected}}`），要求返回 `{"score":0-100,"reason":"..."}`；容错解析（剥离代码围栏、取首个 JSON 对象）。评审模型 ID 必须不等于任何被评测配置的 `model_id` / `fallback_model_id`（创建时校验）。评审调用走 `Provider.Invoke`，同样不写日志。
- `CompositeScorer`：按 `weights` 加权，权重归一化；某分项失败时降级为已成功分项并在 detail 标注。
- 人工分：`eval_run_result.manual_score / manual_by / manual_at / manual_note`；有效分 `score = COALESCE(manual_score, auto_score)`，`score` 列存有效分便于聚合，`auto_score` 单独保留。

### D7：数据模型增量（迁移 000012，只增列/索引，不改一期语义）

| 表 | 变更 |
|---|---|
| `eval_task` | `+scene_id`、`+locked_by`、`+heartbeat_at`、`+started_at`、`+finished_at`；`config` 约定为 `{concurrency, pass_score, rules[], judge{model_id,prompt,weight}, weights}` |
| `eval_candidate` | `+name`、`+published_version_id`（发布产生的版本）、`+sort_no`；`config` 约定见 D2 |
| `eval_run_result` | `+auto_score`、`+manual_score`、`+manual_by`、`+manual_at`、`+manual_note`、`+format_ok BOOLEAN`、`+reused_log_id BIGINT`（无外键）、`+judge_prompt_tokens`、`+judge_completion_tokens`；唯一索引 `(task_id, candidate_id, item_id)` |
| `eval_dataset_item` | 无结构变更（`input_hash` 已存在） |
| `eval_dataset` | `+item_count`（可选缓存，写入/删除条目时更新）；不做则列表时 COUNT |

`eval_run_result` 仍保持“随任务物理删除”：删除任务时先 `DELETE FROM eval_run_result WHERE task_id=$1`，再逻辑删除任务与候选；`ON DELETE CASCADE` 作为兜底。`output` 沿用 JSONB：`{"content": "...", "raw": <可选>}`。

### D8：条目去重与快照

`input_hash = sha256(canonicalJSON(variables))`，canonical 即 Go `encoding/json` 对 `map[string]any` 的排序序列化（键序无关）。写入使用 `INSERT ... ON CONFLICT (dataset_id, input_hash) WHERE deleted_at IS NULL DO NOTHING`，返回新增/跳过计数。

### D9：从日志创建条目

新增端口 `CallLogRepository.ListInputs(ctx, filter, limit)`（只取 `id, input->'variables'`）与复用现有 `Search` 的 count 用于预览。筛选范围强制 `workspace_id` + 评测集所绑 `scene_id`，调用方传入的 scene 过滤被忽略（避免跨场景）。“日志详情一键加入”走同一条创建路径（单条）。

### D10：Excel 导入导出

使用 `excelize`。模板表头 = Scene 生效版本 `variables[].name` + `期望输出` + `标签`（标签以英文逗号分隔）。导入在内存中解析（文件 ≤ 5MB、行数 ≤ `EVAL_MAX_ITEMS`），逐行校验 `Required` 变量；**有任一错误行则整体回滚不入库**，响应 JSON 带 `errors[{row, field, reason}]`，前端提供“下载错误报告”（前端生成 xlsx/CSV，后端不落盘）。期望输出若为合法 JSON 对象/数组则按 JSON 存，否则存为 JSON 字符串（评分时字符串原样比较、其余按紧凑 JSON 比较）。

### D11：报告聚合在 SQL 中完成

`GET /api/admin/eval-tasks/{id}/report` 对 `eval_run_result` 按 `candidate_id` 聚合：`avg(score) FILTER (WHERE status='success')`、`通过率 = count(score >= pass_score) / count(*)`、`格式合法率 = avg(format_ok::int)`、`失败率 = count(status<>'success') / count(*)`、延迟均值与 `percentile_cont(0.95)`、token 求和。差值在服务层相对基线计算。逐条对比接口用 `item_id` 透视，支持分页与过滤（`worse_than_baseline`、`failed`、`reviewed`）。口径写入 specs，前端展示口径提示。

### D12：发布复用 SceneUsecase

`EvalTaskUsecase.Publish(taskID, candidateID, activate bool)` 依赖 `SceneVersionPublisher` 端口（由 `SceneUsecase` 适配：`CreateVersion` + `Activate`）。版本备注 `来自评测任务 #<id> 候选「<name>」`；成功后写 `eval_candidate.published_version_id`；候选本身对应已有版本时仅允许“设为生效”。仅 `completed` 任务可发布。

### D12a：引用保护

Scene 版本在应用层没有删除路径（只有归档），因此「被评测引用的版本只能归档」天然成立；`EvalTaskRepository.VersionReferenced` 作为将来加入版本删除能力时的守卫保留。

### D13：上限配置

`EVAL_MAX_ITEMS`（默认 500，评测集条目数与单任务回放条数）、`EVAL_MAX_CONCURRENCY`（默认 8）、`EVAL_MAX_CALLS`（默认 5000，含评审调用）、`EVAL_MAX_CANDIDATES`（默认 3）。纳入 `config.Load`，启动期校验，保持“重启生效”（与系统设置页的“需重启”分类一致，可后续并入该页）。预估公式：`估算 = N×(1 基线 + C 候选) + 评审调用(N×(1+C))`；基线可复用的条目只在“上界”中计入，预览同时给出“最多/最少”。

### D14：HTTP 接口（均在 `/api/admin` 下，需登录 + 工作空间头）

- 评测集：`GET/POST /eval-datasets`、`GET/PUT/DELETE /eval-datasets/{id}`、条目 `GET/POST /eval-datasets/{id}/items`、`PUT/DELETE /eval-datasets/{id}/items/{itemId}`、`POST /eval-datasets/{id}/items/from-logs`（含 `dryRun` 预览）、`GET /eval-datasets/{id}/template`、`POST /eval-datasets/{id}/import`（multipart）。
- 任务：`GET/POST /eval-tasks`、`POST /eval-tasks/estimate`、`GET/DELETE /eval-tasks/{id}`、`POST /eval-tasks/{id}/start|cancel|publish`、`GET /eval-tasks/{id}/report`、`GET /eval-tasks/{id}/results`（逐条对比）、`PUT /eval-tasks/{id}/results/{resultId}/score`（人工评分）。
- 日志详情加入：复用 `from-logs`，传 `logIds`。

### D15：前端

新增 `features/eval-datasets`（列表、条目表格、从日志创建对话框、Excel 导入/错误报告）与 `features/eval-tasks`（创建向导：评测集 → 候选 → 评分 → 预估确认；详情页：进度条轮询、对比报告表、逐条并排对比、人工评分、发布对话框）。进度用 TanStack Query 轮询（运行中 2s）。侧边栏“评测”分组；`call-logs` 详情页增加“加入评测集”。

## Risks / Trade-offs

- [评测会真实消耗上游 token、成本失控] → 创建前预估 + `EVAL_MAX_*` 硬上限 + 并发上限；评审调用计入预估。
- [LLM 评审不稳定或评审模型带偏见] → 评审模型必须不同于被测模型；解析失败不致命；保留人工复核且以人工分优先；报告同时展示规则分与评审分。
- [30s 心跳过期才接管，重启后有最多 30s 空窗] → 可接受；启动时本实例先清理自己上次的 `locked_by`（实例 ID 持久于进程内，不跨重启，故仍靠过期）。如需更快，可在启动时对 `status=running` 且无活跃心跳的任务立即接管（备选，不作为必须）。
- [结果行崩溃时少量重复调用] → 以 `ON CONFLICT DO NOTHING` 保证不重复落库，仅多耗极少 token。
- [复用基线日志的分区跨表查询较慢] → 一次任务按条目批量 `id = ANY($1)` 查询，保留期 ≤ 30 天分区数有限；失败回退为重跑。
- [Excel 导入同步处理大文件阻塞] → 文件 ≤ 5MB、行数 ≤ `EVAL_MAX_ITEMS`，超限直接拒绝。
- [一期变量宽松渲染与评测集必填校验口径不同] → 评测集仅校验变量定义中 `Required=true` 的变量；回放使用宽松渲染，与线上一致。
- [取消只能中断进行中的 HTTP 调用] → 上游已计费的请求无法撤回，已产出结果保留。
- [多候选 + 多评审使表膨胀] → 候选数上限 3，任务删除物理清理。

## Migration Plan

1. 部署迁移 `000012_eval_phase2`：仅 `ADD COLUMN`（均带默认值/可空）与新增唯一索引，对一期无影响；回滚迁移删除新增列/索引（评测表在一期为空，无数据风险）。
2. 发布后端（含新环境项，均有默认值，无需改配置即可启动）；`eval-scheduler` 随服务启动。
3. 发布前端；评测入口默认可见。
4. 回滚：回退后端镜像即可，评测表中数据保留；如需彻底回滚再执行 `migrate down 1`。

## Open Questions

- 评审提示词是否提供内置模板库（如“准确性 / 格式 / 简洁性”）：首期给出一个默认模板，模板库留待使用反馈后再做。
- 评测任务是否需要“复制任务重跑”：不影响本期 specs，可在实现后按需追加。
