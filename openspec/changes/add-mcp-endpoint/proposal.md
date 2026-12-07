# Proposal

## Why

AI Agent（Claude、IDE 助手等）越来越多地需要直接维护 LLM Hub 的配置：建场景、调版本、上下线模型、发放密钥、排查调用失败。目前这些操作只能通过管理端 UI，或使用依赖浏览器会话 Cookie 的 `/api/admin/*`，不适合 Agent 使用；网关虚拟密钥（`gw_`）只能调用模型，无权管理。需要一个标准 MCP 端点，让 MCP 客户端以独立、可撤销的凭证管理核心资源。

## What Changes

- 新增 MCP 端点 `POST /mcp`（Streamable HTTP，无状态，JSON 应答），实现 `initialize`、`ping`、`tools/list`、`tools/call`。
- 通过 MCP 工具提供四个模块的管理能力：
  - **场景**：场景增删改查、复制，版本增删改查/对比，版本激活与归档，激活历史。
  - **LLM**：供应商与模型的增删改查、启停、同步远端模型、模型连通性测试（凭证只写不读）。
  - **调用日志**：条件检索与详情（只读）。
  - **虚拟密钥**：增删改查与启停（完整 Key 仅在创建时返回一次）。
  - **工作空间**：空间的列表/详情/创建/更新/删除，成员的列表/改角色/移除，邀请的列表/发送/重发/撤销。与其余四组不同，这组工具显式传入空间 ID，可按令牌用户的权限操作令牌所属空间之外的空间。
- 新增 **MCP 管理令牌**（`mcp_` 前缀）：绑定「工作空间 + 创建者用户」，可设过期、可停用/删除，数据库只存哈希；管理端新增令牌管理 API 与页面。
- MCP 调用的权限等同该令牌所属用户在该工作空间的权限，每次调用都实时校验用户状态与成员关系。
- 本次不新增第三方依赖，不改动现有 `/api/admin/*` 与 `/v1/*` 行为。

> 范围追加：工作空间模块（见 `mcp-workspace-tools`）。

## Capabilities

### New Capabilities

- `mcp-access-token`: MCP 管理令牌的签发、校验、撤销，以及 MCP 端点的鉴权与权限继承规则。
- `mcp-management-tools`: MCP 协议行为与场景、LLM、调用日志、虚拟密钥四个模块的管理工具契约。
- `mcp-workspace-tools`: 工作空间、成员、邀请的管理工具契约，含跨空间权限规则。

### Modified Capabilities

<!-- 无：`openspec/specs/` 目前为空，既有行为未形成主 spec，现有 API 行为不变。 -->

## Impact

- 后端（`apps/server`）：新增迁移 `000026_mcp_token`、sqlc 查询、`repository`/`usecase/admin` 令牌用例、新包 `internal/adapter/mcp`（协议与工具）、`adapter/http`（`/mcp` 路由与令牌管理 handler）、`cmd/hub` 装配、swagger 重新生成。
- 前端（`apps/web`）：新增 `features/mcp-tokens` 页面与侧边栏入口，更新 API 客户端。
- 文档：新增 MCP 接入文档（客户端配置示例、工具清单）。
- 安全：新增一类高权限长期凭证；通过哈希存储、仅创建时明文展示、实时权限校验、凭证与完整 Key 不回显来控制风险。
