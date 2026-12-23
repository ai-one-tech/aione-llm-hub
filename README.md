# AiOne LLM Hub

[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Release](https://img.shields.io/github/v/release/ai-one-tech/aione-llm-hub)](https://github.com/ai-one-tech/aione-llm-hub/releases)

企业内部 LLM 调用网关：业务只认 `sceneCode`，供应商、模型、提示词与参数在平台上集中管理，并提供请求日志、用量统计与评测闭环。

> 换模型、改提示词、切供应商，都不用改业务代码、不用重新发版。

## 联系方式

使用中遇到问题或有建议，欢迎加入 QQ 群交流：

- QQ 群号：**1128246944**
- 扫码加入：

<img src="docs/media/qrcode_1796702674576.jpg" alt="QQ 群二维码" width="240" />

## 目录

- [特性](#特性)
- [工作原理](#工作原理)
- [快速开始](#快速开始)
- [部署](#部署)
  - [方式一：Docker Compose（推荐）](#方式一docker-compose推荐)
  - [方式二：Linux 二进制](#方式二linux-二进制)
  - [首次安装向导](#首次安装向导)
  - [升级](#升级)
- [使用方法](#使用方法)
- [调用示例](#调用示例)
- [评测](#评测)
- [MCP 管理端点](#mcp-管理端点)
- [配置](#配置)
- [反向代理](#反向代理)
- [本地开发](#本地开发)
- [发布](#发布)
- [仓库结构](#仓库结构)
- [数据隔离](#数据隔离)
- [FAQ](#faq)
- [许可证](#许可证)

## 特性

- **场景为核心**：业务代码只传 `sceneCode`；供应商、模型、提示词模板、变量、参数、重试与降级全部在平台配置。
- **场景版本不可变**：每次保存生成新版本，可随时切换生效版本、秒级回滚；所有请求日志关联版本号。
- **多种调用入口**：自有入口 + OpenAI 兼容入口（`/v1/chat/completions`、`/v1/responses`、`/v1/models`），支持流式（SSE）与非流式。
- **多供应商**：OpenAI 兼容协议与 Anthropic 协议，协议转发以透传为主。
- **重试与降级**：上游失败时按场景配置自动重试并降级到备用模型。
- **请求日志与审计**：请求/响应、耗时、token、结果状态可检索，响应头 `X-Trace-Id` 直达日志；日志按日分区，到期自动清理。
- **操作审计**：登录、改密、账号与权限、供应商 / 模型 / 虚拟密钥 / MCP 令牌、场景及版本、评测、系统设置和 SQL 控制台等管理端写操作均留痕（操作人、来源、IP、对象与变更摘要，敏感值不落库），仅超级管理员可在「审计」页查看；记录只增不改，按 `AUDIT_RETENTION_DAYS` 自动清理。
- **用量统计**：按工作空间 / 场景/ 模型维度统计调用量与 token。
- **总览**：登录后的默认首页（`/`），用流程图展示平台定位、上游调用方、下游供应商与各功能模块，点击节点直达对应页面；用量统计位于 `/dashboard`。
- **评测闭环**：评测集（历史调用筛选 / Excel 导入）→ 候选回放 → 规则 / LLM / 人工评分 → 基线对比 → 发布为场景新版本。
- **MCP 管理端点**：标准 MCP（`POST /mcp`），让 Claude Code 等 AI Agent 直接管理场景、模型、调用日志、虚拟密钥与工作空间，详见 [docs/mcp.md](docs/mcp.md)。
- **多工作空间隔离**：数据层通过 PostgreSQL 行级安全强制隔离，不依赖接口自觉。
- **开箱即用**：单个镜像 / 单个二进制同时托管后端与前端，首次访问进入安装向导，无需手写配置。

## 工作原理

```
业务系统 ──(sceneCode + 变量 + 虚拟密钥)──▶  aione LLM Hub  ──▶  供应商 A / B / …
                                          │   ├─ 渲染提示词模板
                                          │   ├─ 应用场景版本的模型与参数
                                          │   ├─ 失败重试 / 降级
                                          │   └─ 异步写入请求日志与用量
                                          └─ 管理后台：供应商、场景、虚拟密钥、日志、评测
```

详细设计见 [概要设计.md](概要设计.md)。

## 快速开始

只需要 Docker 与 Docker Compose：

```bash
git clone https://github.com/ai-one-tech/aione-llm-hub.git
cd aione-llm-hub
docker compose up -d --build
```

浏览器访问 `http://<host>:40001`，按[首次安装向导](#首次安装向导)设置超级管理员并选择「本地数据库」即可。

## 部署

两种方式均需要 PostgreSQL（≥ 13，需支持分区表与行级安全），且**应用账号必须是非超级用户**，否则行级安全不生效。完整的部署与配置说明见 [docs/deploy.md](docs/deploy.md)。

### 方式一：Docker Compose（推荐）

仓库根目录的 `docker-compose.yml` 包含 hub 与内置 PostgreSQL，无需任何配置：

```bash
docker compose up -d --build
```

- 对外端口默认 `40001`（映射到容器内 40001），数据库端口**不映射**到宿主机。
- 内置 PostgreSQL 首次启动时自动创建非超级用户应用账号与业务库（见 `deploy/postgres/init`）。
- 数据持久化在两个命名卷：`pgdata`（数据库）与 `hub-config`（安装向导生成的连接串与会话密钥）。

常用环境变量（写在同目录 `.env` 文件中，**须在首次启动前设置**，已有数据卷再改不会生效）：

| 变量 | 默认 | 说明 |
|---|---|---|
| `HUB_PORT` | `40001` | 对外端口 |
| `SETUP_TOKEN` | 空 | 安装令牌；**公网部署务必设置**，向导第一步需输入 |
| `APP_DB_USER` / `APP_DB_PASSWORD` / `APP_DB_NAME` | `aione` / `aione_llm_hub` / `aione_llm_hub` | 内置库的应用账号、密码（建议只用字母数字）、库名 |
| `POSTGRES_ADMIN_PASSWORD` | `postgres` | 数据库超级用户密码（仅容器内初始化使用） |

```bash
# 示例 .env
HUB_PORT=40001
SETUP_TOKEN=请换成一串随机字符
APP_DB_PASSWORD=请换成强密码
```

使用已有的外部 PostgreSQL：删除 compose 中的 `postgres` 服务及 `hub` 的 `depends_on` / `SETUP_LOCAL_DATABASE_URL`，在向导里选择「远程数据库」；或直接设置 `DATABASE_URL` / `SESSION_SECRET` / `SETUP_COMPLETED=true` 环境变量跳过向导。

若要使用 Docker Hub 上的预构建镜像而非本地构建，将 `hub.image` 改为发布的镜像名并去掉 `build: .`，再 `docker compose pull && docker compose up -d`。

常用运维命令：

```bash
docker compose ps                  # 状态
docker compose logs -f hub         # 日志
docker compose restart hub         # 重启
docker compose down                # 停止（保留数据）
docker compose down -v             # 停止并删除数据（不可恢复）
```

### 方式二：Linux 二进制

适合不使用容器的环境。每个 [Release](https://github.com/ai-one-tech/aione-llm-hub/releases) 提供 `linux/amd64` 压缩包（含服务、迁移工具、迁移脚本、前端静态资源、环境模板与 systemd 单元），无需安装 Go / Node。

**1. 准备 PostgreSQL**

创建**非超级用户**应用账号与业务库：

```sql
CREATE ROLE aione LOGIN PASSWORD '请换成强密码';
CREATE DATABASE aione_llm_hub OWNER aione;
```

**2. 下载并解压**

```bash
VERSION=v1.0.0   # 换成实际版本
curl -LO https://github.com/ai-one-tech/aione-llm-hub/releases/download/${VERSION}/aione-llm-hub-${VERSION}-linux-amd64.tar.gz
curl -LO https://github.com/ai-one-tech/aione-llm-hub/releases/download/${VERSION}/aione-llm-hub-${VERSION}-linux-amd64.tar.gz.sha256
sha256sum -c aione-llm-hub-${VERSION}-linux-amd64.tar.gz.sha256

sudo useradd -r -s /usr/sbin/nologin aione
sudo mkdir -p /opt/aione-llm-hub
sudo tar -xzf aione-llm-hub-${VERSION}-linux-amd64.tar.gz -C /opt/aione-llm-hub --strip-components=1
sudo chown -R aione:aione /opt/aione-llm-hub
```

目录内容：`hub`（服务）、`migrate`（迁移工具）、`migrations/`、`web/`（前端）、`env/`（各环境模板，向导与「系统设置」页会在此写入 `settings.<APP_ENV>.json`，须对运行用户可写）、`aione-llm-hub.service`。

**3. 配置并启动（systemd）**

```bash
sudo mkdir -p /etc/aione-llm-hub
sudo tee /etc/aione-llm-hub/hub.env >/dev/null <<'EOF'
SETUP_TOKEN=请换成一串随机字符
EOF
sudo chmod 600 /etc/aione-llm-hub/hub.env

sudo cp /opt/aione-llm-hub/aione-llm-hub.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now aione-llm-hub
sudo journalctl -u aione-llm-hub -f
```

服务默认监听 `:40001`（可用 `HTTP_ADDR` 修改）。访问 `http://<host>:40001` 进入安装向导，数据库选择「**远程数据库**」，填入第 1 步创建的账号与库。

> 不想用向导时，在 `hub.env` 中直接配置 `DATABASE_URL`、`SESSION_SECRET`（≥ 32 位随机串）与 `SETUP_COMPLETED=true`，服务以正常模式启动，并通过 `AUTO_MIGRATE=true`（单元已默认开启）自动执行迁移。首次启动会在日志中输出一次随机初始管理员密码。

**4. 手动运行（调试用）**

```bash
cd /opt/aione-llm-hub
APP_ENV=prod WEB_DIST_DIR=web MIGRATIONS_DIR=migrations ENV_DIR=env \
  AUTO_MIGRATE=true COOKIE_SECURE=false ./hub
```

手动执行迁移：`APP_ENV=prod DATABASE_URL=... SESSION_SECRET=x MIGRATIONS_DIR=migrations ./migrate up`。

> 通过纯 HTTP 访问时需保持 `COOKIE_SECURE=false`，否则浏览器不会保存登录会话；启用 HTTPS 后改为 `true`。

### 首次安装向导

1. 设置超级管理员账号、密码，选择数据库（本地内置 / 远程）；若配置了 `SETUP_TOKEN`，先输入令牌；
2. 点「下一步」：检测连通性、版本、是否非超级用户、建表权限、目标库是否已初始化、配置目录是否可写；
3. 开始初始化：执行迁移、创建管理员、保存配置，**无需重启进程**即切换为正常模式；
4. 完成后用刚设置的账号登录。向导只能使用一次。

> **安全提示**：初始化完成前任何能访问该端口的人都能完成安装。公网部署务必设置 `SETUP_TOKEN` 或限制来源。

### 升级

- **Docker Compose**：`git pull && docker compose up -d --build`（镜像升级后 `AUTO_MIGRATE=true` 会自动执行新增迁移）。
- **Linux 二进制**：下载新版本压缩包，停服务后覆盖 `hub`、`migrate`、`migrations/`、`web/`（**保留 `env/settings.*.json`**），再 `systemctl start aione-llm-hub`。

升级前建议备份数据库。既有部署若直接用 `DATABASE_URL` 配置，升级前请先设置 `SETUP_COMPLETED=true`，详见 [docs/deploy.md](docs/deploy.md) §3。

## 使用方法

在管理后台按以下顺序完成接入：

1. **工作空间**：按团队 / 项目隔离数据。
2. **供应商与模型**：添加供应商（OpenAI 兼容或 Anthropic），填写地址与密钥，登记可用模型。
3. **场景**：定义 `sceneCode`、提示词模板与变量、模型与参数、重试与降级；保存为新版本并设为生效。
4. **虚拟密钥**：为业务系统生成 `gw_xxx` 密钥（可限定范围）。
5. **业务调用**：见下方[调用示例](#调用示例)。
6. **观测与优化**：在「请求日志」检索请求、在「用量统计」看趋势，用[评测](#评测)验证新模型 / 新提示词后发布新版本。

## 调用示例

```bash
# OpenAI 兼容入口：model 填 sceneCode，最后一条 user 消息的 content 为 JSON 对象，作为变量
curl -X POST http://localhost:40001/v1/chat/completions \
  -H 'Authorization: Bearer gw_xxx' -H 'Content-Type: application/json' \
  -d '{"model":"summary.news","messages":[{"role":"user","content":"{\"text\":\"…\"}"}]}'

# OpenAI Responses 入口：调用链路与上面一致，input 中最后一条 user 消息作为变量，响应为 Responses 格式
curl -X POST http://localhost:40001/v1/responses \
  -H 'Authorization: Bearer gw_xxx' -H 'Content-Type: application/json' \
  -d '{"model":"summary.news","input":"{\"text\":\"…\"}"}'
```

也可直接使用任意 OpenAI SDK，只需把 `base_url` 指向 `http://<host>:<port>/v1`、`api_key` 填网关虚拟密钥、`model` 填 `sceneCode`：

```python
from openai import OpenAI
client = OpenAI(base_url="http://localhost:40001/v1", api_key="gw_xxx")
resp = client.chat.completions.create(
    model="summary.news",
    messages=[{"role": "user", "content": '{"text": "…"}'}],
)
print(resp.choices[0].message.content)
```

带多媒体的调用（变量 + 图片 / 音频 / 视频 / 文件）：最后一条 user 消息的 `content` 用数组，`text` 片段放变量 JSON，其余片段放媒体。网关渲染模板后，把媒体片段挂到最后一条 user 消息上再发给上游：

```python
resp = client.chat.completions.create(
    model="page.profile",
    messages=[{"role": "user", "content": [
        {"type": "text", "text": '{"page_no": 3}'},
        {"type": "image_url",                                   # 图片：URL 或 base64 data URL
         "image_url": {"url": "data:image/jpeg;base64,..."},
         "x_source_url": "https://oss.example.com/p3.jpg"},     # 可选：原始地址
        {"type": "input_audio",                                 # 音频：data 为纯 base64
         "input_audio": {"data": "<base64>", "format": "mp3"},
         "x_source_url": "https://oss.example.com/a.mp3"},
        {"type": "video_url",                                   # 视频：仅部分兼容上游支持
         "video_url": {"url": "https://oss.example.com/v.mp4"}},
        {"type": "file",                                        # 文件（PDF 等）：data URL 或 file_id
         "file": {"filename": "doc.pdf", "file_data": "data:application/pdf;base64,...",
                  "x_source_url": "https://oss.example.com/doc.pdf"}},  # 也可放在内层对象里
    ]}],
)
```

- 支持的片段类型：`image_url` / `input_image`、`input_audio`、`audio_url`、`video_url`、`file` / `input_file`。Responses 协议用 `input_image` / `input_file`，Anthropic 协议用 `image` / `document` 块，同样支持 `x_source_url`。
- `x_source_url` 是网关扩展字段（可选，放在片段同级或 `image_url` / `file` 等内层对象里）：转发上游前会被剥离；调用日志只保留这个地址，不保存 base64，评测回放时可据此重新下载。不传时，若片段本身是 http(s) 地址则记录它，否则日志里只留类型、mime 与长度，没有来源。
- 请求体上限由 `MAX_REQUEST_BODY_BYTES` 控制（默认 64 MiB）；场景绑定的模型须支持对应输入。
- 调用日志中记录的原始请求（debug / `GLOBAL_DEBUG`）里，base64 内容（data URL、`input_audio.data`、`file_data`）会被替换为占位，只保留 mime 与长度。
- 发往 Anthropic 类型上游时：`file` 转为 document 块，`file_id`、音频、视频不支持，会返回错误而不是静默丢弃。

说明：

- 变量均为可选，便于其他工具做测试调用：不传变量时按场景变量默认值渲染模板（无默认值的按空串）；最后一条 user 消息不是 JSON 对象时，不渲染模板，消息原样传给上游（仍使用场景的模型、参数、重试与降级配置）。
- 响应头 `X-Trace-Id` 可用于在请求日志中检索。
- OpenAI 入口会忽略调用方传入的 `temperature` 等参数及 system / 历史消息，以场景版本配置为准。
- 健康检查：`GET /healthz`。

### API 文档

`local-dev`、`local-uat`、`uat` 默认开放 `/swagger/index.html`；`prod`、`local-prod` 默认关闭（`SWAGGER_ENABLED=true` 可显式开启）。

## 评测

在 **评测集** 中固化输入样本（可含期望输出），在 **评测任务** 中用候选配置（换模型 / 改提示词 / 改参数）回放，并与基线（默认为场景当前生效版本）对比质量分、通过率、格式合法率、失败率、延迟与 token；通过后手动发布为场景新版本，是否设为生效由人决定。

- 评测调用**不经网关**，不写入线上请求日志与用量统计；回放结果随评测任务保留，删除任务时一并物理删除。
- 评分：规则校验（JSON 合法 / 必需字段 / 正则 / 与期望输出一致或包含）、LLM 评审（评审模型须不同于被测模型）、二者加权组合；可对单条人工打分，人工分优先。
- 任务状态与进度持久化在数据库，调度基于租约心跳：进程重启或实例切换后任务自动续跑，已完成的 (配置, 条目) 不会重复调用上游；多实例不会重复执行同一任务。
- 评测会**真实调用上游模型并消耗 token**。创建任务前可预估调用量，并受以下环境项约束（均有默认值，修改后重启生效，也可在「系统设置」页的「评测」分组查看）：

| 变量 | 默认 | 说明 |
|---|---|---|
| `EVAL_MAX_ITEMS` | 500 | 评测集 / 单任务最大条目数 |
| `EVAL_MAX_CONCURRENCY` | 8 | 回放最大并发（任务并发超过时按上限收敛） |
| `EVAL_MAX_CALLS` | 5000 | 单任务最大上游调用量（含评审） |
| `EVAL_MAX_CANDIDATES` | 3 | 单任务最大候选数 |

## MCP 管理端点

提供标准 [MCP](https://modelcontextprotocol.io) 端点 `POST /mcp`（Streamable HTTP，JSON-RPC 2.0），AI Agent / MCP 客户端可直接管理 **场景（含版本）、供应商与模型、调用日志、虚拟密钥、工作空间**，共 48 个工具。

1. 管理端「网关 → MCP 令牌」创建令牌（`mcp_` 开头；仅超级管理员或工作空间管理员可操作）。令牌绑定当前工作空间与创建者，权限等同创建者，每次调用实时校验，停用 / 过期 / 用户被移出空间即失效。
2. 配置客户端，以 Claude Code 为例：

```bash
claude mcp add --transport http llm-hub https://hub.example.com/mcp \
  --header "Authorization: Bearer mcp_xxxxxxxx"
```

- **工作空间**：令牌只绑定一个空间，工具默认作用于该空间；场景、调用日志、虚拟密钥类工具可传可选参数 `workspaceId` 切换到创建者有权访问的其他空间（非成员按「不存在」处理）。供应商 / 模型为平台级，无此参数。建议首次操作前先调 `workspace_current` 确认所在空间。
- **鉴权**：只接受 MCP 令牌，不接受管理端会话 Cookie，也不接受网关虚拟密钥（`gw_`）。
- 列表类工具支持分页与过滤；完整工具清单、安全约定见 [docs/mcp.md](docs/mcp.md)。

## 配置

配置优先级：**进程环境变量 > 设置文件 `settings.<APP_ENV>.json` > `.env.<APP_ENV>` > 代码默认值**。管理端「系统设置」页保存的修改写入设置文件。

`APP_ENV` 必须显式指定，取值 `local-dev` / `local-uat` / `local-prod` / `uat` / `prod`，未设置或非法时启动失败。

常用变量：

| 变量 | 说明 |
|---|---|
| `APP_ENV` | 运行环境（必填；Docker 镜像与 systemd 单元默认 `prod`） |
| `DATABASE_URL` | PostgreSQL 连接串（非超级用户账号） |
| `SESSION_SECRET` | 会话签名密钥，≥ 32 位随机串 |
| `SETUP_COMPLETED` | 为 `true` 时走正常模式，否则进入安装向导 |
| `SETUP_TOKEN` | 安装令牌，公网部署务必设置 |
| `AUTO_MIGRATE` | 启动时自动执行迁移，默认 `false` |
| `COOKIE_SECURE` | 会话 Cookie 是否带 Secure，HTTP 访问时设为 `false` |
| `HTTP_ADDR` | 监听地址，默认 `:40001` |
| `LOG_RETENTION_DAYS` | 请求日志保留天数，默认 30 |
| `AUDIT_RETENTION_DAYS` | 审计日志保留天数，默认 365，`0` 表示永久保留；即时生效 |

完整变量表、热生效项与回滚方式见 [docs/deploy.md](docs/deploy.md) §2。

## 反向代理

置于 nginx 等反向代理之后时，**务必关闭对 SSE 响应的缓冲**并把读超时设得足够长：

```nginx
location / {
    proxy_pass http://127.0.0.1:40001;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_buffering off;
    client_max_body_size 64m;   # 带 base64 图片的请求体较大，须不小于 MAX_REQUEST_BODY_BYTES
    proxy_read_timeout 600s;
}
```

启用 HTTPS 后请设置 `COOKIE_SECURE=true`。

## 本地开发

前置：Go 1.26+、Node 24+、pnpm、一个可连接的 PostgreSQL（≥ 13，**应用账号需是非超级用户**）。

```bash
pnpm install                       # 安装前端依赖

# 1) 配置：编辑 apps/server/env/.env.local-dev 中的 DATABASE_URL 等
# 2) 迁移数据库
make migrate-up APP_ENV=local-dev

# 3) 启动后端与前端（Vite，端口见 apps/web/vite.config.ts）
make run-server APP_ENV=local-dev
pnpm dev:web
```

`local-dev` 的开发账号为 `admin / admin123`（仅本地开发；首次启动自动创建，用户存于数据库，可在「用户管理」中维护）。

| 命令 | 说明 |
|---|---|
| `make run-server APP_ENV=…` | 启动后端 |
| `make dev-server APP_ENV=…` | 热重载启动后端 |
| `make build-server` / `pnpm build:web` | 构建后端 / 前端 |
| `make test-server` / `make vet-server` | 后端测试 / 静态检查 |
| `make migrate-up\|migrate-down\|migrate-new\|migrate-version` | 数据库迁移（`migrate-down N=1`、`migrate-new NAME=…`） |
| `make sqlc` | 由 `migrations/` 与 `queries/` 生成数据访问代码 |
| `make swag` | 生成 OpenAPI 文档（`apps/server/docs`） |
| `make gen-client` | 由 `swagger.json` 生成前端 TypeScript 类型（需先 `make swag`） |
| `pnpm gen` | 依次执行 sqlc、swag、前端类型生成 |
| `pnpm lint:web` | 前端 lint |

改动接口后的顺序：修改 handler 注解 → `make swag` → `make gen-client`。

## 发布

仓库内置一个 GitHub Actions 发布工作流，推送 `v*` tag 或在 Actions 页面手动触发：

| 工作流 | 产物 |
|---|---|
| `release.yml` | 推 tag（`v*`）或手动触发：前后端只编译一次，并行完成两件事：① 打包 `aione-llm-hub-<tag>-linux-amd64.tar.gz`（附 `.sha256`）上传到该 tag 的 GitHub Release 附件；② 基于同一份产物构建镜像并推送到 Docker Hub（需配置 `DOCKERHUB_USERNAME` / `DOCKERHUB_TOKEN`） |

```bash
git tag v1.0.0 && git push origin v1.0.0
```

两个工作流都支持在 Actions 页面手动触发并指定已存在的 tag，用于失败重试（会覆盖同名附件 / 镜像）。带 `-` 后缀的 tag（如 `v1.0.0-rc1`）会被标记为预发布。

## 仓库结构

```
apps/
  server/   后端：Go + gin，Clean Architecture（domain / usecase / adapter / infra）
  web/      前端：React + shadcn-admin（Vite、Tailwind、TanStack）
deploy/     PostgreSQL 初始化脚本、systemd 单元
docs/       部署等文档
Dockerfile / docker-compose.yml / Makefile
```

## 数据隔离

所有工作空间级业务表含 `workspace_id`，应用层通过 `withWorkspace` 事务（设置 `app.workspace_id`）访问，并启用 PostgreSQL 行级安全作为兜底。**应用数据库账号不得是超级用户或 `BYPASSRLS` 角色**，否则行级安全不生效。

## FAQ

**登录后立刻掉线 / 无法保持登录？** 通过 HTTP 访问时需 `COOKIE_SECURE=false`；通过 HTTPS 访问需 `true`。

**启动提示迁移落后或 dirty？** 设置 `AUTO_MIGRATE=true`，或手动执行 `migrate up`；dirty 状态需人工排查，详见 [docs/deploy.md](docs/deploy.md)。

**服务一直进入安装向导？** 已有部署请设置 `SETUP_COMPLETED=true`；或删除了 `hub-config` 卷 / `settings.*.json`，在向导中选择「跳过数据库初始化」接管原库。

**流式响应卡顿 / 一次性返回？** 检查反向代理是否关闭了缓冲（见[反向代理](#反向代理)）。

**日志会无限增长吗？** 不会。请求日志按日分区，按 `LOG_RETENTION_DAYS` 自动删除过期分区。

## 许可证

[Apache License 2.0](LICENSE)
