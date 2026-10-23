## Why

企业内部多个业务系统调用大模型时，面临供应商/模型频繁切换、提示词与参数需持续调优、调用缺少审计与问题定位手段的痛点。仓库目前只有 monorepo 骨架（配置加载、workspace 列表接口、前端模板），尚无任何可用业务能力。按 `概要设计.md` 的一期范围（M1~M7）交付统一的 LLM 调用网关，让业务代码只认 `sceneCode`，配置变更不再改业务代码。

## What Changes

- 新增管理端账号密码登录（账号来自 `ADMIN_ACCOUNTS` 环境配置，签名会话），保护全部 `/api/admin/**` 接口
- 新增工作空间管理（增删改查），并在数据层强制隔离（仓储带工作空间 + PostgreSQL 行级安全兜底）
- 新增 API Key 管理（`gw_` 前缀、过期时间、场景白名单、启停、列表脱敏、一期明文存储）
- 新增平台级供应商与模型管理（OpenAI 兼容 / Anthropic 两类协议，被引用模型只能停用）
- 新增 Scene 与不可变版本管理（提示词模板 `{{var}}`、变量定义、调用参数、降级模型、生效切换与回滚、版本对比）
- 新增网关调用：自有入口 `POST /v1/scenes/{sceneCode}/invoke`、OpenAI 兼容入口 `POST /v1/chat/completions`、`GET /v1/models`；支持流式/非流式透传、首字节前重试与降级、流式 usage 估算
- 新增调用日志（按时间分区、异步批量入库、检索与详情、按 `LOG_RETENTION_DAYS` 清理过期分区）
- 新增用量统计（日聚合增量更新、多维度趋势与排行看板）
- 新增 React 管理后台页面：登录、工作空间切换、API Key、供应商/模型、Scene/版本、调用日志、用量看板
- 评测相关（M8/M9）本期**不实现**，仅在迁移中预留评测表结构（`eval_dataset`、`eval_dataset_item`、`eval_task`、`eval_candidate`、`eval_run_result`）
- 现有 `GET /api/admin/workspaces` 保持路径兼容，纳入登录保护（**BREAKING**：未登录访问将返回 401）

假设（对应设计文档 12.3 待确认项，按文档当前设计处理）：OpenAI 兼容入口中最后一条 user 消息不是合法 JSON 对象时返回 400；调用方传入的 `temperature` 等参数及 system/历史消息一律忽略；OpenAI 兼容入口纳入一期。

## Capabilities

### New Capabilities

- `admin-auth`: 管理端账号密码登录、会话签发与校验、登出、当前账号信息
- `workspace`: 工作空间管理、请求级工作空间上下文与数据层隔离（行级安全）
- `api-key`: 调用端 API Key 的生成、启停、过期、场景白名单、脱敏展示与校验
- `provider-model`: 平台级供应商与模型注册、协议适配配置、停用与引用保护
- `scene-version`: Scene 管理、不可变版本、生效版本切换/回滚、版本对比、缓存失效
- `gateway-invoke`: 自有入口与 OpenAI 兼容入口、`/v1/models`、模板渲染、流式与非流式转发、重试与降级
- `call-log`: 调用日志记录（异步有界队列）、检索与详情、分区维护与保留期清理
- `usage-stats`: token 用量日聚合、多维度趋势与排行查询

### Modified Capabilities

<!-- 无：openspec/specs 当前为空，没有既有能力 -->

## Impact

- **后端 `apps/server`**：新增 domain/usecase/adapter/infra 各层代码；新增迁移（workspace 扩展、api_key、provider、model、scene、scene_version、call_log 分区表、usage_daily_stat、评测预留表、RLS 策略）与 sqlc 查询；新增依赖 `golang-migrate`、`golang.org/x/crypto`（bcrypt）、会话签名库（或自实现 HMAC）；重新生成 swagger 文档
- **前端 `apps/web`**：在 shadcn-admin 模板上新增业务 features 与路由，通过后端 OpenAPI 生成 TypeScript 客户端；移除/替换模板示例页面
- **API**：新增 `/api/admin/**` 管理接口与 `/v1/**` 调用接口；调用入口鉴权为 `Authorization: Bearer <API Key>`
- **运维**：新增环境项（如会话有效期、日志队列大小等，均有默认值）；Docker 部署与已有 PostgreSQL（>12）对接；`Makefile` 增加 `migrate` 目标
- **数据**：日志表分区由应用定时任务创建/清理，不依赖 pg_partman
