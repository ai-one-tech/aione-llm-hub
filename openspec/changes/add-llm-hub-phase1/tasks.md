## 1. 基础设施

- [x] 1.1 `Makefile` 增加 `migrate-up` / `migrate-down` / `migrate-new` 目标（golang-migrate，读取 `APP_ENV` 对应配置，`prod`/`local-prod` 需 `CONFIRM_PROD=true`）；验证：`make migrate-up APP_ENV=local-dev` 能执行已有 `000001` 迁移
- [x] 1.2 `infra/config` 增加可选项 `SESSION_TTL_HOURS`(12)、`LOG_QUEUE_SIZE`(10000)、`MAX_REQUEST_BODY_BYTES`(1MiB)，并更新 `env/.env.example` 与五个环境文件；验证：`go test ./internal/infra/config/...` 覆盖默认值与非法值
- [x] 1.3 `internal/pkg` 增加统一应用错误类型（含 HTTP 状态映射）、API Key 脱敏、随机串生成工具；验证：单元测试覆盖脱敏与随机性
- [x] 1.4 `adapter/http` 增加统一错误响应与请求 ID/访问日志中间件（日志不含 Authorization）；验证：构造请求断言响应体结构与日志不含敏感头
- [x] 1.5 启动时检查迁移版本，落后则启动失败；验证：对未迁移库启动返回明确错误

## 2. 管理端登录（admin-auth）

- [x] 2.1 实现 bcrypt 密码校验与 HMAC 签名会话（签发/校验/过期），启动时校验 `ADMIN_ACCOUNTS` 哈希可识别；验证：单元测试覆盖签名篡改、过期、错误密码
- [x] 2.2 实现 `POST /api/admin/auth/login`、`/logout`、`GET /api/admin/auth/me` 与会话中间件，保护全部 `/api/admin/**`（`/healthz` 与 login 除外）；验证：未登录访问 `/api/admin/workspaces` 返回 401，登录后 200
- [x] 2.3 用例层通过 `context` 传递操作人，`created_by` 使用登录账号名；验证：创建资源后记录的 `created_by` 为账号名

## 3. 工作空间与隔离基座（workspace）

- [x] 3.1 迁移 `000002`：补全 workspace 唯一索引与通用列（沿用 `000001`），创建应用低权限数据库角色说明与 `app.workspace_id` 约定；验证：迁移 up/down 成功
- [x] 3.2 实现仓储 `WithWorkspace(ctx, wsID, fn)`（事务内 `set_config`），并为工作空间 CRUD 编写 sqlc 查询与 usecase、handler；验证：创建/重复 code 返回 409/删除后可重建/列表不含已删除
- [x] 3.3 实现 `X-Workspace-Id` 中间件（缺失 400、不存在 404）；验证：对 Scene 列表接口分别用有效/缺失/无效头请求
- [x] 3.4 提供 RLS 辅助迁移模板（`ENABLE`+`FORCE ROW LEVEL SECURITY` 与策略），后续业务表迁移复用；验证：集成测试用应用角色断言「未设置上下文无数据、跨空间读取无结果」

## 4. 供应商与模型（provider-model）

- [x] 4.1 迁移 `000003`：`provider`、`model` 表（平台级、逻辑删除、`task_type` 预留）；验证：迁移 up/down 成功
- [x] 4.2 sqlc 查询、port、repository、usecase、handler：供应商与模型的增删改查与停用，凭证不回显明文；验证：创建/脱敏/非法类型 400
- [x] 4.3 引用保护：模型被 Scene 版本引用时删除返回 409（先预留引用检查接口，Scene 切片接入）；验证：单元测试使用 fake 仓储覆盖
- [x] 4.4 swag 注解并运行 `make sqlc swag`；验证：`/swagger/index.html` 可见新接口

## 5. Scene 与版本（scene-version）

- [x] 5.1 迁移 `000004`：`scene`、`scene_version`（含 RLS、`(scene_id, version_no)` 唯一、不可变约束触发器可选）；验证：迁移 up/down 成功且 RLS 生效
- [x] 5.2 领域层：提示词 `{{var}}` 解析与校验、变量定义校验、版本号递增；验证：单元测试覆盖未声明变量、默认值、必填缺失
- [x] 5.3 usecase + repository + handler：Scene CRUD、新建版本、版本列表、归档（生效版本不可归档）；验证：同空间重复 sceneCode 409、不同空间可同名
- [x] 5.4 设为生效/回滚（记录操作人与时间、触发缓存失效）与版本对比接口；验证：切换后读取生效版本变更，对比返回差异字段
- [x] 5.5 接入模型引用保护（4.3）并校验新版本引用的模型存在且启用；验证：引用停用模型返回 400，删除被引用模型 409
- [x] 5.6 进程内缓存（`adapter/cache`）：Scene 生效版本缓存与主动失效；验证：单元测试覆盖命中、失效、TTL

## 6. API Key（api-key）

- [ ] 6.1 迁移 `000005`：`api_key`（RLS、Key 值唯一、白名单 JSONB、`last_used_at`）及受限的「按 Key 值反查」函数/角色；验证：迁移 up/down，反查函数仅返回最小字段
- [ ] 6.2 usecase + repository + handler：创建（`gw_` 前缀）、列表脱敏、详情完整、启停、逻辑删除；验证：列表脱敏、详情完整、停用/删除后缓存失效
- [ ] 6.3 API Key 缓存与鉴权用例（有效性、过期、白名单判断）；验证：单元测试覆盖 401（无效/过期/停用）与 403（白名单）
- [ ] 6.4 `last_used_at` 通过后台批量更新（与日志 worker 共用，先提供接口）；验证：调用后短延迟内更新

## 7. 网关核心（gateway-invoke）

- [ ] 7.1 定义 `port.Provider` 与 `UpstreamRequest/Response/Stream`；实现 `openai_compat` 非流式透传（共享 `http.Client`、供应商凭证替换、请求体上限）；验证：用 `httptest` 假上游断言路径、头、Authorization 被替换
- [ ] 7.2 渲染 + `usecase/gateway.Execute` 非流式链路，实现 `POST /v1/scenes/{sceneCode}/invoke`，`traceId` 放响应头；验证：用假 Provider 覆盖成功、变量缺失 400、Scene 不存在 404、忽略调用方工作空间
- [ ] 7.3 `openai_compat` 流式：行缓冲 SSE 旁路解析、`include_usage`、相邻 chunk 空闲超时、逐事件 Flush；验证：解析器单测覆盖半行/粘包/`[DONE]`/注释行，假上游端到端流式正确
- [ ] 7.4 Handler 侧 `Sink` 实现与客户端断开感知；验证：中途断开时上游请求被取消且日志事件状态为「中断」
- [ ] 7.5 重试与降级（仅首字节前）；验证：主模型失败自动切降级并标记 `fallback_used`；流已开始后失败不再降级
- [ ] 7.6 估算 token（`usage_estimated`）；验证：上游无 usage 时有估算值且被标记
- [ ] 7.7 `POST /v1/chat/completions`：变量提取（最后一条 user，非 JSON 对象 400）、忽略调用方参数与其他消息、OpenAI 风格错误体；验证：覆盖设计规范中全部场景
- [ ] 7.8 `GET /v1/models`（按白名单过滤）；验证：白名单 `[a,b]` 仅返回 a、b
- [ ] 7.9 `anthropic` 适配器：请求转换、非流式与流式事件转换、usage 提取、不支持字段 400；验证：转换单元测试（含流式事件序列）
- [ ] 7.10 调用入口的 swag 注解与 `BearerAuth` 标注；验证：Swagger 页面展示鉴权方式

## 8. 调用日志与用量（call-log / usage-stats）

- [ ] 8.1 迁移 `000006`：`call_log` 日分区父表（RLS、索引）与 `usage_daily_stat`（唯一维度键）；验证：迁移 up/down 成功
- [ ] 8.2 `infra/worker`：有界 channel 非阻塞投递（满则丢弃并计数）、批量落库、同批用量内存合并后 `ON CONFLICT DO UPDATE` 累加、优雅停机刷出；验证：单元/集成测试覆盖累加、队列满、停机刷出
- [ ] 8.3 网关接入日志守卫（`defer` 投递，覆盖成功/失败/中断，日志不含 Authorization 与完整 Key）；验证：三种结局均产生日志
- [ ] 8.4 分区维护任务：启动及每日确保未来分区存在，删除早于 `LOG_RETENTION_DAYS` 的分区；验证：集成测试构造过期分区被删除、缺分区写入可自愈
- [ ] 8.5 日志检索与详情接口（时间范围、Scene、版本、模型、状态、入口类型、traceId、bizId；默认最近 24h、最大跨度 30d）；验证：组合筛选与跨空间隔离
- [ ] 8.6 用量趋势与排行接口（补零日期、按 Scene/版本/模型/Key 分组、token 降序）；验证：数据构造后断言补零与排序
- [ ] 8.7 迁移 `000007`：评测预留表（`eval_dataset`、`eval_dataset_item`、`eval_task`、`eval_candidate`、`eval_run_result`），不生成业务接口；验证：迁移 up/down 成功

## 9. 前端（apps/web）

- [ ] 9.1 清理模板示例页面与导航，保留布局/主题/组件，配置 Vite 代理 `/api`、`/v1`；验证：`pnpm lint:web` 与 `pnpm build:web` 通过
- [ ] 9.2 `make gen-client`：swag 转 OpenAPI 3 并生成 TypeScript 客户端；验证：生成产物可被类型检查通过
- [ ] 9.3 登录页、鉴权守卫（基于 `/auth/me`）、登出；验证：未登录跳转登录页，登录后进入首页
- [ ] 9.4 工作空间管理页与顶栏切换器（写入本地存储并注入 `X-Workspace-Id`）；验证：切换后列表请求携带对应头
- [ ] 9.5 供应商与模型管理页；验证：增删改查与停用、凭证不回显
- [ ] 9.6 Scene 列表与详情页：版本列表、新建版本（模板/变量/参数/模型/降级）、设为生效/回滚、版本对比；验证：流程可走通并正确展示差异
- [ ] 9.7 API Key 页：创建后展示完整 Key、列表脱敏、启停、白名单与过期设置；验证：停用后列表状态同步
- [ ] 9.8 调用日志页（组合检索、详情抽屉含变量与渲染后提示词）；验证：筛选与分页正常
- [ ] 9.9 用量看板（趋势图、各维度排行）；验证：空数据与有数据均正确渲染

## 10. 收尾

- [ ] 10.1 编写 `Dockerfile`（后端）与部署说明（挂载 `.env.<APP_ENV>`、环境变量覆盖、前端静态资源托管）；验证：`docker build` 成功
- [ ] 10.2 更新根 `README`/`package.json` 脚本说明；验证：按文档从零启动本地 dev 环境
- [ ] 10.3 端到端冒烟：创建工作空间 → 供应商/模型 → Scene 版本并生效 → 建 Key → 自有入口与 OpenAI 入口（流式/非流式）调用 → 日志与用量可查；验证：手工走查并记录结果
