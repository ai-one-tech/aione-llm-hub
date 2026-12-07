# Design

## Context

- 后端为 Go + gin 分层结构（`adapter/http` → `usecase/admin` → `port` → `adapter/repository`/sqlc）。四个模块的业务规则全部在 `usecase/admin`（`SceneUsecase`、`ProviderUsecase`、`ApiKeyUsecase`、`CallLogUsecase`），HTTP handler 只做 DTO 转换；用例通过 `reqctx` 读取当前工作空间与操作人。
- 管理端鉴权依赖会话 Cookie（`requireSession`）+ `X-Workspace-Id`（`requireWorkspace` 校验成员关系）；网关鉴权依赖 `gw_` 虚拟密钥，二者都不适合 MCP 客户端。
- 工作空间角色：`super`（全局）、`admin`、`member`；`CanManageRole` 判定管理权限。除 `super` 专属接口（如读供应商凭证）外，空间内资源接口对全部成员开放。
- 项目未引入任何 MCP 库，`go.mod` 无相关依赖。

## Goals / Non-Goals

**Goals:**
- MCP 工具直接复用既有 usecase，保证与 UI 行为、校验、错误信息一致，不复制业务规则。
- 令牌独立于会话与网关密钥，可撤销、可过期、仅存哈希。

**Non-Goals:**
- 不做 SSE 流式、服务端推送、会话保持、MCP resources/prompts 能力。
- 不做 OAuth 授权流程、令牌细粒度 scope（只读/读写）、按令牌限流。
- 不提供超级管理员专属的「整体替换空间成员」（`setMembers`）与用户管理；成员通过邀请加入、逐个调整角色。
- 不覆盖场景/供应商的批量导入导出、Excel、评测、用量统计、Playground、用户与工作空间管理、系统设置。

## Decisions

1. **自实现最小 MCP（JSON-RPC 2.0 over Streamable HTTP，无状态）**，不引入第三方 SDK。
   所需方法仅 `initialize/ping/tools/list/tools/call` 与通知，约百行，且符合「无新依赖」约束。每个请求独立鉴权，无需 `Mcp-Session-Id`。
   备选：官方 go-sdk——依赖体积与版本跟随成本高于收益；协议升级时可再替换（工具层与传输层分离以便替换）。
   *假设*：目标客户端（Claude Code、Cursor 等）支持无会话的 Streamable HTTP + JSON 应答；实现阶段用至少一个真实客户端验证。

2. **新包 `internal/adapter/mcp`**：`server.go`（协议与分发）、`tools_*.go`（scene/llm/calllog/apikey 四组，每个工具 = 名称 + JSON Schema + handler）。工具 handler 解析参数后调用 usecase，输出统一用 JSON 文本内容。`adapter/http` 仅挂载 `POST /mcp` 并做令牌鉴权中间件。

3. **令牌模型**：新表 `mcp_token(id, workspace_id, user_id, name, token_hash, token_prefix, status, expire_at, last_used_at, created_by, created_at, updated_at)`。令牌 = `mcp_` + 32 字节随机 base64url；存 SHA-256 哈希用于鉴权（高熵随机值无需慢哈希），`token_hash` 唯一索引。为支持「再次查看」，另存 `token_enc`（可空）：AES-256-GCM 加密，密钥由 `SESSION_SECRET` 经 SHA-256 派生；更换 `SESSION_SECRET` 后旧令牌仍可鉴权但无法再查看（返回明确错误）。查看权限仅限令牌所属用户与超级管理员，避免空间管理员借他人令牌提权。`last_used_at` 异步/节流更新（同一令牌 ≥1 分钟才写一次）避免每次调用写库。
   备选：复用 `api_key` 表加标志——会让网关密钥权限膨胀且明文存储（现有 `api_key` 存明文以便 UI 回显），故否决。

4. **权限 = 令牌所属用户权限，每次调用实时求值**：鉴权后调用既有 `CheckActive`（用户启用）+ `MembershipUsecase.CanAccess`（空间访问）；通过则把 `workspaceID` 与 `operator=用户名` 写入 `reqctx`，再调用 usecase。令牌创建仅限空间管理员（`CanManageRole`），与「发放高权限凭证」的敏感度匹配；令牌用户之后若降为普通成员，仍按其当前角色执行（目前资源接口对成员开放，与 UI 一致）。

5. **敏感数据策略**：供应商凭证工具层不输出（DTO 中剔除或脱敏）；虚拟密钥完整值仅 `api_key_create` 返回，`list/get` 返回脱敏值（比 UI `get` 更严，因为 MCP 结果会进入 LLM 上下文与客户端日志）；call_log 详情正文超过 32KB 截断并带 `truncated: true`。

6. **错误映射**：`apperr` 业务错误 → 工具结果 `isError:true` + 原 message（便于 Agent 自我纠正）；5xx/panic → JSON-RPC `-32603` 且不暴露底层原因；鉴权失败在 HTTP 层 401（不进入 JSON-RPC）。

7. **请求体限制**：沿用 `MaxBodyBytes` 运行期配置，超限返回 413。

8. **工作空间工具走「显式空间 ID + 实时角色判定」**，放在 `adapter/mcp/tools_workspace.go`。与四组资源工具不同，它们不读令牌所属空间，而是对参数 `workspaceId` 调用 `TeamUsecase.RoleOf`/`MembershipUsecase.CanAccess` 求值：无访问权按「不存在」返回；管理类操作要求 `CanManageRole`；`workspace_create` 要求超级管理员（令牌用户 `IsSuper`）。校验逻辑与 `router.go` 中 `requireWorkspace`/`requireManage`/`requireSuper` 对齐，抽成可复用的授权函数，避免 HTTP 与 MCP 两套规则漂移。
   工作空间为软删除（`deleted_at`），故不能依赖外键级联；令牌所属空间被删除时，由 `Authenticate` 校验空间存在来使令牌失效。
   邀请工具复用 `TeamUsecase.Invite/Resend/Revoke`，工具结果剔除邀请链接/令牌。实现时发现 `SetBaseURL` 在生产装配中从未调用，站点地址目前只来自浏览器请求的 `baseUrl`，故 `workspace_invitation_create/resend` 增加可选参数 `baseUrl`（未配置站点地址时必填）。
   备选：把工作空间工具也锁定令牌所属空间——无法创建/删除空间，不满足需求，已否决。

9. **令牌管理放在管理端**（`wsAPI` + `requireManage`，路径 `/api/admin/mcp-tokens`）：增删改查与启停；前端新增 `features/mcp-tokens` 页面，创建后弹窗一次性展示令牌与客户端配置片段，复制统一走 `@/lib/clipboard`（http 环境 `navigator.clipboard` 不可用）。

## Risks / Trade-offs

- [高权限长期凭证泄漏] → 鉴权只用哈希、明文不落库（密文加密存储，仅本人/超管可查看）、支持过期与一键停用、每次实时校验用户状态、日志不含令牌；文档建议设置过期时间。
- [Agent 误删/误改生产配置] → 工具描述中标注破坏性操作；删除类工具沿用既有引用保护（被引用模型不可删）；写操作记录工具名/令牌 ID/操作人（现有系统无统一审计表，仅服务日志）。*后续可选*：令牌只读 scope。
- [自实现协议与客户端兼容性] → 严格遵循 JSON-RPC 与 MCP 规范版本协商（回显客户端支持的版本，不支持则返回自身最新），用真实客户端冒烟验证。
- [`model_test`/`provider_sync_models` 会向上游发请求产生费用或延迟] → 沿用管理端既有超时，工具描述中说明副作用。
- [调用日志正文大，撑爆 Agent 上下文] → 列表不含正文，详情截断，分页上限沿用 500 并在工具默认 `pageSize=20`。

- [工作空间删除不可逆，且既有 `Delete` 无引用保护，仅软删除空间行，空间内数据保留但不可达，恢复需直接改库] → 工具描述标注破坏性；`workspace_delete` 要求显式参数 `confirmCode`（须等于空间 code）才执行，防止 Agent 误调；
- [跨空间工具放宽了「令牌=单空间」的边界，令牌泄漏的影响面扩大到用户所有空间] → 授权始终以用户当前角色实时判定；令牌创建仅限管理员；文档建议用最小权限账号签发令牌。
- [邀请会向外部邮箱发邮件] → 沿用管理端逻辑与限制；工具描述标注副作用。

## Migration Plan

1. 部署含迁移 `000026_mcp_token` 的版本（仅新增表，向后兼容）；`down` 删除该表。
2. 回滚：回退版本即可，`/mcp` 不存在不影响其它入口；令牌数据可保留。
3. 无需配置项；`/mcp` 与 `/v1/*`、`/api/admin/*` 并列，反向代理需放行该路径。
