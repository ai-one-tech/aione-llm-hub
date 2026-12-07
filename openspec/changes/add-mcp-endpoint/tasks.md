# Tasks

## 1. 令牌存储与用例

- [x] 1.1 新增迁移 `000026_mcp_token`（up/down）与 `queries/mcp_token.sql`，重新生成 sqlc；验证：本地 up→down→up 成功，`go build ./...` 通过
- [x] 1.2 `domain.McpToken`、`port.McpTokenRepository`、`repository/mcp_token.go`；验证：集成测试覆盖创建、按哈希查询、启停、删除、按工作空间列表
- [x] 1.3 `usecase/admin/mcp_token.go`：创建（`mcp_` 前缀随机值、SHA-256 哈希、一次性返回明文）、列表、启停、删除、`Authenticate`（状态/过期/用户启用/空间访问校验，`last_used_at` 节流更新）；验证：单测覆盖过期、停用、用户停用、移出空间、非管理员创建被拒、明文不落库

## 2. 令牌管理 API

- [x] 2.1 `adapter/http/mcp_token.go` 与 `router.go` 注册 `/api/admin/mcp-tokens`（`requireManage`）及 swagger 注解，`make swag` 重新生成；验证：handler 测试覆盖 201 一次性明文、列表脱敏、普通成员 403、停用后 401

## 3. MCP 协议层

- [x] 3.1 `adapter/mcp/server.go`：JSON-RPC 解析、`initialize`（版本协商）、`ping`、`tools/list`、`tools/call`、通知 202、错误码（-32700/-32601/-32602/-32603）、工具注册表与 `apperr`→`isError` 映射；验证：单测覆盖握手、未知方法/工具、非法 JSON、业务错误与内部错误映射
- [x] 3.2 `/mcp` 路由与鉴权中间件（Bearer，拒绝 Cookie 与 `gw_`，401 不泄露原因，GET 405，体积限制 413），装配工作空间与操作人到 `reqctx`，记录工具调用日志（工具名、令牌 ID、结果，不含凭证）；验证：HTTP 测试覆盖有效/无效/过期令牌与跨空间隔离

## 4. 工具实现

- [x] 4.1 场景工具组（场景 CRUD+复制、版本 CRUD/对比/激活/归档、激活历史）；验证：单测覆盖创建→建版本→激活闭环、归档生效版本被拒、编码非法
- [x] 4.2 LLM 工具组（供应商 CRUD/启停/同步远端模型，模型 CRUD/启停/测试），凭证只写不读；验证：单测断言所有响应不含凭证，删除被引用模型被拒
- [x] 4.3 调用日志工具组（`call_log_search`、`call_log_get`（支持 id 或 traceId 二选一定位），详情正文 32KB 截断标记）；验证：单测覆盖过滤条件、跨度超限、截断标记
- [x] 4.4 虚拟密钥工具组（CRUD/启停），完整 Key 仅创建返回；验证：单测覆盖 list/get 脱敏、停用后网关缓存失效
- [x] 4.5 跨空间隔离测试：用空间 A 令牌访问空间 B 的 ID，四类资源均返回「不存在」；验证：测试通过

- [x] 4.6 工作空间工具组（`workspace_list/get/create/update/delete`、`workspace_member_list/set_role/remove`、`workspace_invitation_list/create/resend/revoke`）：抽出共享授权函数并与 HTTP 中间件共用；`workspace_delete` 需 `confirmCode`；邀请结果不含链接/令牌；`WorkspaceRepository.Delete` 已核对为仅软删除工作空间行（空间内数据保留但不可达），写入工具描述；验证：单测覆盖非超管创建被拒、普通成员改角色/移除/邀请被拒、不能移除/改自己、无权空间表现为不存在、`confirmCode` 不符被拒、删除所属空间后令牌 401
- [x] 4.7 令牌随空间失效：工作空间为软删除，`Authenticate` 已校验空间存在（已在 1.3 实现并有单测）；本项只需验证 `workspace_delete` 后原令牌调用 `/mcp` 返回 401

## 5. 前端与文档

- [x] 5.1 `features/mcp-tokens` 页面（列表、创建、一次性展示令牌与客户端配置片段、启停、删除）、侧边栏入口、`make gen-client`；复制走 `@/lib/clipboard`；验证：`tsc --noEmit` 与前端测试通过，浏览器手动创建/停用令牌
- [x] 5.2 新增 `docs/mcp.md`（接入步骤、客户端配置示例、工具清单、安全建议），并在 `adapter/http/docs/usage.md` 增加指引；验证：用文档中的配置从真实 MCP 客户端完成 `tools/list` 与一次写操作

## 5b. 令牌再次查看

- [x] 5b.1 迁移 `000027_mcp_token_enc`（`token_enc` 可空）与 sqlc；`pkg/secret` 增加 AES-GCM `Seal/Open`；创建时写入密文；验证：加解密往返与篡改/错误密钥失败的单测，迁移 up→down→up
- [x] 5b.2 `McpTokenUsecase.Reveal` 与 `GET /api/admin/mcp-tokens/:id/token`（仅所属用户或超管；旧令牌/解密失败给明确错误），列表 DTO 增加 `viewable`；验证：单测覆盖本人可看、他人管理员 403、超管可看、旧令牌提示、密钥变更报错、取回的值可通过鉴权
- [x] 5b.3 前端「查看」入口（行菜单，仅 `viewable` 且有权限时可用），复用令牌/接入配置弹窗，不长期缓存；更新页面说明与 `docs/mcp.md`；验证：`tsc`/`eslint` 通过，浏览器实测创建后可再次查看

## 6. 集成验证

- [x] 6.1 端到端冒烟：创建令牌 → 客户端建场景/供应商/模型/版本并激活 → 创建虚拟密钥 → 用该密钥调用 `/v1/chat/completions` → 通过 `call_log_search` 查到该调用；验证：全链路成功，`go test ./...` 与 `go vet ./...` 通过
