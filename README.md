# aione LLM Hub

企业内部 LLM 调用网关：业务只认 `sceneCode`，供应商、模型、提示词与参数在平台上集中管理，并提供调用日志、用量统计。

- 设计文档：[概要设计.md](概要设计.md)
- 部署说明：[docs/deploy.md](docs/deploy.md)
- 一期范围：工作空间、API Key、供应商与模型、Scene 与版本、网关调用（自有入口 + OpenAI 兼容入口，流式/非流式、重试降级）、调用日志、用量统计。评测（二期）仅预留表结构。

## 仓库结构

```
apps/
  server/   后端：Go + gin，Clean Architecture（domain / usecase / adapter / infra）
  web/      前端：React + shadcn-admin（Vite、Tailwind、TanStack）
docs/       部署等文档
Makefile    统一命令入口
```

## 本地开发

前置：Go 1.22+、Node 24+、pnpm、一个可连接的 PostgreSQL（> 12，**应用账号需是非超级用户**）。

```bash
pnpm install                       # 安装前端依赖

# 1) 配置：编辑 apps/server/env/.env.local-dev 中的 DATABASE_URL 等
# 2) 迁移数据库
make migrate-up APP_ENV=local-dev

# 3) 启动后端（默认监听 .env 中的 HTTP_ADDR）与前端（Vite，端口见 apps/web/vite.config.ts）
make run-server APP_ENV=local-dev
pnpm dev:web
```

`local-dev` 的开发账号为 `admin / admin123`（仅本地开发，哈希见 `.env.local-dev`）。

`APP_ENV` 必须显式指定，共五个环境：`local-dev`、`local-uat`、`local-prod`、`uat`、`prod`；进程环境变量优先于 `.env.<APP_ENV>` 文件。详见 [docs/deploy.md](docs/deploy.md)。

### 常用命令

| 命令 | 说明 |
|---|---|
| `make run-server APP_ENV=…` | 启动后端 |
| `make build-server` / `pnpm build:web` | 构建后端 / 前端 |
| `make migrate-up\|migrate-down\|migrate-new\|migrate-version` | 数据库迁移（`migrate-down N=1`、`migrate-new NAME=…`） |
| `make sqlc` | 由 `migrations/` 与 `queries/` 生成数据访问代码 |
| `make swag` | 生成 OpenAPI 文档（`apps/server/docs`） |
| `make gen-client` | 由 `swagger.json` 生成前端 TypeScript 类型（需先 `make swag`） |
| `pnpm gen` | 依次执行 sqlc、swag、前端类型生成 |
| `pnpm lint:web` | 前端 lint |

改动接口后的顺序：修改 handler 注解 → `make swag` → `make gen-client`。

### API 文档

`local-dev`、`local-uat`、`uat` 默认开放 `/swagger/index.html`；`prod`、`local-prod` 默认关闭（`SWAGGER_ENABLED=true` 可显式开启）。

## 调用示例

在管理后台创建工作空间 → 供应商与模型 → Scene（保存版本并设为生效）→ API Key 后：

```bash
# OpenAI 兼容入口：model 填 sceneCode，最后一条 user 消息的 content 为 JSON 对象，作为变量
curl -X POST http://localhost:8080/v1/chat/completions \
  -H 'Authorization: Bearer gw_xxx' -H 'Content-Type: application/json' \
  -d '{"model":"summary.news","messages":[{"role":"user","content":"{\"text\":\"…\"}"}]}'

# OpenAI Responses 入口：调用链路与上面一致，input 中最后一条 user 消息作为变量，响应为 Responses 格式
curl -X POST http://localhost:8080/v1/responses \
  -H 'Authorization: Bearer gw_xxx' -H 'Content-Type: application/json' \
  -d '{"model":"summary.news","input":"{\"text\":\"…\"}"}'
```

变量均为可选，便于其他工具做测试调用：不传变量时按 Scene 变量默认值渲染模板（无默认值的按空串）；最后一条 user 消息不是 JSON 对象时，不渲染模板，消息原样传给上游（仍使用 Scene 的模型、参数、重试与降级配置）。

响应头 `X-Trace-Id` 可用于在调用日志中检索。OpenAI 入口（`/v1/chat/completions`、`/v1/responses`）会忽略调用方传入的 `temperature` 等参数及 system/历史消息，以 Scene 版本配置为准。

## 数据隔离

所有工作空间级业务表含 `workspace_id`，应用层通过 `withWorkspace` 事务（设置 `app.workspace_id`）访问，并启用 PostgreSQL 行级安全作为兜底。**应用数据库账号不得是超级用户或 `BYPASSRLS` 角色**，否则行级安全不生效。
