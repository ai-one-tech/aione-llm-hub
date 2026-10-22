## 1. 迁移、领域与配置

- [ ] 1.1 新增迁移 `000012_eval_phase2`（up/down）：按 design D7 为 `eval_task / eval_candidate / eval_run_result` 追加列，`eval_run_result` 增加唯一索引 `(task_id, candidate_id, item_id)`；验证：`make migrate-up APP_ENV=local-dev` 与 `migrate-down 1` 往返成功，一期表数据不受影响
- [x] 1.2 `infra/config` 增加 `EVAL_MAX_ITEMS`(500)、`EVAL_MAX_CONCURRENCY`(8)、`EVAL_MAX_CALLS`(5000)、`EVAL_MAX_CANDIDATES`(3)，更新 `env/.env.example` 与五个环境文件；验证：`go test ./internal/infra/config/...` 覆盖默认值与非法值
- [x] 1.3 `domain` 新增评测实体（EvalDataset、EvalItem、EvalTask、EvalCandidate、EvalResult、候选配置快照、任务配置、评分详情）、任务状态机（合法流转校验函数）、输入哈希（规范化 JSON → sha256）；验证：单元测试覆盖状态流转矩阵与哈希对键序不敏感

## 2. 数据访问（sqlc + repository）

- [x] 2.1 编写 `queries/eval_dataset.sql`：评测集与条目 CRUD、去重批量插入（`ON CONFLICT DO NOTHING` 返回新增数）、条目分页、条目计数；运行 `make sqlc`；验证：生成代码编译通过
- [x] 2.2 编写 `queries/eval_task.sql`：任务/候选创建与查询、状态 CAS 流转、租约抢占（`FOR UPDATE SKIP LOCKED`）、心跳刷新、进度更新、删除（先删结果再逻辑删除）；验证：生成代码编译通过
- [x] 2.3 编写 `queries/eval_result.sql`：结果幂等插入、已完成 `(candidate,item)` 集合查询、人工评分更新、按候选聚合（均值/通过率/格式合法率/失败率/P95/token）、逐条透视分页与过滤；验证：生成代码编译通过
- [ ] 2.4 `usecase/port` 定义评测仓储、`EvalLeaseRepository`、`SceneVersionPublisher`、`CallLogRepository.ListInputs / GetByIDs` 端口；`adapter/repository` 实现并遵守 `WithWorkspace` / 调度器 RLS bypass 约定；验证：db 集成测试断言跨工作空间读不到评测数据、删除任务后结果行被物理清除

## 3. 评测集（eval-dataset）

- [x] 3.1 `usecase/admin` 评测集用例：CRUD（绑定 Scene 校验、同名冲突 409、逻辑删除）、条目新增/修改/删除（`Required` 变量校验、去重、修改后重复拒绝）；验证：fake 仓储单元测试覆盖 spec 中各场景
- [x] 3.2 从日志创建条目：`dryRun` 预览计数、上限截断、强制限定工作空间与所绑 Scene、记录 `source_log_id`、单条/批量 `logIds` 加入；验证：单元测试覆盖截断提示与跨 Scene 拒绝
- [x] 3.3 Excel 模板下载与导入（引入 `excelize`）：表头 = 变量 + 期望输出 + 标签，逐行校验、任一错误行整体回滚并返回 `errors[{row,field,reason}]`、行数/文件大小上限；验证：单元测试构造 xlsx 覆盖通过/错误行/携带期望输出/超限
- [ ] 3.4 HTTP handler 与路由（design D14 评测集部分）+ swag 注解，运行 `make swag`；验证：`/swagger/index.html` 可见接口，curl 走通创建→导入→列表

## 4. 评分器（eval-scoring）

- [x] 4.1 实现 `Scorer` 接口与 `RuleScorer`（json_valid / required_fields / regex / equals_expected / contains_expected，无期望输出跳过匹配类）；验证：表驱动单元测试覆盖每条规则及 `format_ok` 判定
- [x] 4.2 实现 `LLMJudgeScorer`（模板渲染 `{{input}}{{output}}{{expected}}`、容错解析 `{"score","reason"}`、解析失败返回可识别错误）与 `CompositeScorer`（权重归一化、分项失败降级）；验证：fake Provider 单元测试覆盖解析成功/代码围栏/垃圾输出/分项降级
- [x] 4.3 任务创建校验：评审模型不得等于任一被测配置的主/降级模型；验证：单元测试覆盖拒绝场景
- [x] 4.4 人工评分用例：覆盖自动分、保留 `auto_score` 与评分人/时间/备注、运行中可评；验证：单元测试断言 `score = COALESCE(manual, auto)`

## 5. 评测任务（eval-task）

- [x] 5.1 抽出 `gateway.BuildBody` 与可重试判定的共享函数（行为不变）；验证：`go test ./internal/usecase/gateway/...` 全部通过
- [x] 5.2 候选配置快照构建：指定已有版本 / 基线之上覆盖，校验模型可用（停用拒绝）、Scene 无生效版本时要求显式基线；验证：单元测试覆盖三种来源与拒绝场景
- [x] 5.3 预估与上限校验（`POST /eval-tasks/estimate` 及创建时复核）：样本数、候选数、并发、总调用量（含评审）；验证：单元测试覆盖公式与各上限拒绝
- [x] 5.4 实现 `Replayer`：渲染 → 非流式调用 → 重试/降级 → 评分 → 幂等写结果，不触碰日志 Sink 与用量；验证：fake Provider 测试断言失败条目不影响其余条目，且全程未调用 CallRecorder
- [x] 5.5 基线复用：批量按 `id = ANY` 取来源日志，版本一致且成功则复用并标记 `reused_log_id`，否则重跑；验证：单元测试覆盖复用 / 日志已清理 / 版本不一致三种分支
- [ ] 5.6 实现 `EvalScheduler`（`infra/worker`）：租约抢占、10s 心跳、断点续跑（跳过已有结果）、受控并发（`errgroup.SetLimit`）、取消感知（轮询状态 + 本进程 cancel）、完成/失败收口、单实例最多 2 个任务；随 `cmd/hub` 组合根启动与优雅退出；验证：集成测试覆盖「中途杀进程后续跑不重复落结果」与「双实例仅一个执行」
- [ ] 5.7 任务用例与 handler：创建、启动、取消、删除（运行中拒绝、连带物理删结果）、详情与进度、列表；验证：单元测试覆盖状态机非法流转，curl 走通创建→启动→取消→删除
- [ ] 5.8 隔离验证：运行一个完整评测任务后断言 `call_log` 与 `usage_daily_stat` 无新增；验证：集成测试

## 6. 对比报告与发布（eval-report-publish）

- [x] 6.1 报告用例：按候选聚合指标、相对基线差值、运行中部分报告含进度、失败口径；验证：fixture 数据单元/集成测试核对每个指标数值
- [ ] 6.2 逐条对比接口：并排返回基线与各候选输出/得分/token/耗时，支持 `worse_than_baseline / failed / reviewed` 过滤与分页；验证：测试覆盖三种过滤
- [x] 6.3 发布用例：仅 `completed` 可发布，复用 `SceneUsecase.CreateVersion` 并写备注溯源，`activate` 时调用 `Activate` 并失效缓存，候选对应已有版本时只允许设为生效，回填 `published_version_id`；验证：fake 发布器单元测试覆盖四个场景
- [x] 6.4 引用保护：Scene 版本被评测候选/基线引用时只能归档不可删除；验证：单元测试覆盖；确认现有版本删除/归档路径行为一致
- [ ] 6.5 路由与 swag（任务、报告、results、score、publish），运行 `make swag`；验证：swagger 可见，curl 走通报告与发布

## 7. 前端（apps/web）

- [x] 7.1 运行 `make gen-client` 更新 OpenAPI 客户端，新增侧边栏“评测”分组与路由骨架；验证：`pnpm --filter @aione/web build` 通过
- [ ] 7.2 `features/eval-datasets`：列表、详情条目表格（增删改、期望输出/标签）、从日志创建对话框（筛选 + 预览数量 + 上限）、Excel 模板下载 / 导入 / 错误报告下载；验证：本地联调手动走通导入成功与错误行两条路径
- [ ] 7.3 `call-logs` 详情页增加“加入评测集”入口（选择同 Scene 的评测集）；验证：联调加入后评测集条目出现且来源日志可追溯
- [ ] 7.4 `features/eval-tasks` 创建向导：选择评测集 → 配置基线/候选（版本或覆盖）→ 评分策略 → 预估确认；验证：联调创建任务，超限时显示后端拒绝原因
- [ ] 7.5 任务详情：进度轮询（运行中 2s）、启动/取消/删除、对比报告表（指标 + 差值 + 口径提示）、逐条并排对比与过滤、人工评分、发布对话框（是否设为生效）；验证：联调跑通一次完整评测并发布新版本
- [x] 7.6 复制类操作统一使用 `@/lib/clipboard` 的 `copyText`（http 环境下 `navigator.clipboard` 不可用）；验证：代码检索无直接调用 `navigator.clipboard`

## 8. 收尾

- [x] 8.1 补充文档：更新 `README.md` 二期功能与新增环境项、`概要设计.md` 状态标注二期已落地项；验证：文档评审
- [ ] 8.2 端到端验收：造数据 → 创建评测集 → 回放基线与候选 → 评分与人工复核 → 对比 → 发布并设为生效 → 线上调用命中新版本且日志/用量不含评测调用；验证：按此清单手动走通并记录结果
- [ ] 8.3 `go vet ./... && go test ./...` 与前端 lint/build 全部通过；验证：命令输出无失败
