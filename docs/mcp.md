# MCP 管理端点

LLM Hub 提供标准 [MCP](https://modelcontextprotocol.io)（Model Context Protocol）端点 `POST /mcp`，让 AI Agent / MCP 客户端直接管理 **场景、LLM（供应商与模型）、调用日志、虚拟密钥、工作空间**。

- 传输：Streamable HTTP，无状态，JSON 应答（不支持 SSE、不需要会话 ID）。
- 协议：JSON-RPC 2.0，支持 `initialize`、`ping`、`tools/list`、`tools/call`；`GET /mcp` 返回 405。
- 鉴权：`Authorization: Bearer mcp_xxx`（**MCP 管理令牌**）。不接受管理端会话 Cookie，也不接受网关虚拟密钥（`gw_` 只能调用模型）。

## 1. 创建令牌

管理端左侧「网关 → MCP 令牌」（仅超级管理员或工作空间管理员可见/可操作）→「创建令牌」。

- 令牌绑定 **当前工作空间** 与 **创建者**，权限等同创建者在该空间的权限，且 **每次调用实时校验**：用户被停用、被移出空间、空间被删除、令牌停用/过期/删除，都会立即返回 401。
- 鉴权只用令牌的 SHA-256 哈希，**数据库不存明文**；为支持再次查看，另存 AES-256-GCM 密文（密钥派生自 `SESSION_SECRET`）。请设置过期时间，并用最小权限账号签发。
- **再次查看**：列表行菜单「查看」可再次获取完整令牌与接入配置，仅 **令牌所属用户本人或超级管理员** 可用（令牌继承签发者权限，其他管理员不能借此提权）。升级前创建的旧令牌没有密文，无法再次查看；更换 `SESSION_SECRET` 后旧令牌仍可鉴权，但无法再次查看，需重新创建。
- 令牌值不会出现在日志与错误信息中。

## 2. 配置客户端

端点地址为 `<站点地址>/mcp`（本地开发 `http://127.0.0.1:40001/mcp`）。

Claude Code：

```bash
claude mcp add --transport http llm-hub https://hub.example.com/mcp \
  --header "Authorization: Bearer mcp_xxxxxxxx"
```

通用 JSON 配置：

```json
{
  "mcpServers": {
    "llm-hub": {
      "type": "http",
      "url": "https://hub.example.com/mcp",
      "headers": { "Authorization": "Bearer mcp_xxxxxxxx" }
    }
  }
}
```

验证（应返回工具列表）：

```bash
curl -s https://hub.example.com/mcp \
  -H "Authorization: Bearer mcp_xxxxxxxx" -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

反向代理需放行 `/mcp` 路径（与 `/v1/*`、`/api/admin/*` 并列）。

## 3. 权限与隔离

- 场景、调用日志、虚拟密钥、LLM（供应商/模型）工具默认 **作用于令牌绑定的工作空间**，均支持可选参数 `workspaceId` 显式切换到令牌用户可访问的其他空间；无权访问的空间一律按「不存在」处理。**首次操作前建议先调 `workspace_current`**，一次拿到当前空间、当前用户与该空间权限，确认没在错误的空间里新建资源；要操作其他空间，用 `workspace_list` 找到目标空间后传 `workspaceId`。
- 供应商/模型属于工作空间，**模型 ID 在各空间互不相通**：跨空间创建场景时，必须用 `model_list` 并传目标空间的 `workspaceId` 查出该空间的模型 ID，不要复用当前空间的 ID。
- 工作空间类工具（`workspace_*`）显式传 `workspaceId`，按令牌用户在该空间的实时角色授权：创建空间仅超级管理员；更新/删除/成员与邀请管理需空间管理员或超级管理员；无权访问的空间表现为「不存在」。
- 业务失败以 `isError: true` 的工具结果返回，文案与管理端一致，便于 Agent 自我纠正；内部错误返回 JSON-RPC `-32603`，不暴露底层原因。
- 每次工具调用在服务日志记录 `tool`、`tokenId`、`workspaceId`、结果状态（不含参数中的凭证）。

## 4. 安全约定

| 项 | 行为 |
| --- | --- |
| 供应商凭证 | 只写不读，任何工具都不回显，仅返回 `credentialConfigured` |
| MCP 令牌完整值 | 明文不落库；密文仅本人/超管可经管理端查看，不通过 MCP 工具暴露 |
| 虚拟密钥完整值 | 仅 `api_key_create` 返回一次，其余工具只返回脱敏值 `keyMasked` |
| 邀请链接 | 邀请相关工具不返回链接/令牌，只返回状态；未配置站点地址时需传 `baseUrl` |
| 调用日志详情 | 请求/响应正文超过 32KB 会被截断，并标注 `truncated` 与 `truncatedFields` |
| 删除工作空间 | 需额外传 `confirmCode`（等于空间 code）；仅软删除，空间内数据保留但不可达，令牌随之失效 |
| 副作用 | `model_test`、`provider_sync_models` 会请求上游（可能产生费用/延迟）；`workspace_invitation_create/resend` 会发邮件 |

## 工具清单（48 个）

### 场景

| 工具 | 说明 |
| --- | --- |
| `scene_activation_list` | 分页查询场景的生效版本切换历史（最新在前），含切换前后版本 ID、操作人与时间。pageSize 默认 20，最大 200。返回 total、page、pageSize 与 items。 |
| `scene_copy` | 复制场景及其全部版本：名称加「 副本」、编码加「_copy」，归档状态保留，原生效版本对应的新版本同样为生效。返回新场景。 |
| `scene_create` | 创建场景。sceneCode 为 2~63 位字母、数字、下划线、点或连字符且以字母或数字开头，工作空间内唯一，留空则自动生成 10 位小写字母；taskType 为 chat（推理，默认）或 embedding（嵌入），创建后不可修改。新场景无版本，需再调用 scene_version_create 与 scene_version_activate 才能被网关调用。 |
| `scene_delete` | 删除场景及其全部版本，不可恢复；删除后按该场景编码的网关调用立即失败。请先确认无调用方依赖。 |
| `scene_get` | 按 ID 查询场景详情（编码、名称、类型、当前生效版本 ID 等）。 |
| `scene_list` | 分页列出当前工作空间的场景摘要（id、sceneCode、name、taskType、status、生效版本号 activeVersionNo、生效模型 activeModelId、降级模型 activeFallbackModelId）。支持 keyword（匹配编码或名称，不区分大小写）、status、taskType 过滤；pageSize 默认 50，最大 200。返回 total、page、pageSize 与 items。完整详情（描述、创建人、时间等）请用 scene_get。 |
| `scene_update` | 修改场景的名称、描述与编码（整体覆盖，name 必填）。sceneCode 留空表示不变；修改编码会影响按旧编码调用的网关调用方。taskType 若传入必须与现有一致，场景类型创建后不可修改。 |
| `scene_version_activate` | 将指定版本设为场景的生效版本（上线新版本或回退历史版本均用此工具）。立即生效于网关调用，并记录一条切换历史；已归档版本不能生效；目标已是生效版本时无操作。 |
| `scene_version_archive` | 归档某个版本（归档后不可修改或设为生效）。当前生效版本不能归档，需先切换生效版本。 |
| `scene_version_compare` | 对比同一场景的两个版本，返回两个版本的完整配置 a、b 与逐字段差异 diffs（different 为 true 表示该字段不同）。 |
| `scene_version_create` | 为场景新增一个版本（版本号自增）。新版本不会自动生效，需调用 scene_version_activate。配置与当前最新版本完全一致时拒绝。推理场景须提供 promptTemplate，模板变量须在 variableDefs 声明；嵌入场景忽略模板、变量与参数。 |
| `scene_version_get` | 查询场景某个版本的完整配置（提示词模板、变量、参数、模型、降级、超时、重试、状态）。 |
| `scene_version_list` | 分页列出场景的版本（按版本号倒序，首项为最新），每项含相对上一版本的变更字段 changedFields。支持 status 过滤（active/archived）；pageSize 默认 20，最大 200。返回 total、page、pageSize 与 items。 |
| `scene_version_update` | 原地覆盖某版本的配置（整体覆盖，不生成新版本、版本号不变）。已归档版本不可修改；若该版本是当前生效版本，修改立即作用于网关调用。 |

### LLM（供应商）

| 工具 | 说明 |
| --- | --- |
| `provider_create` | 创建模型供应商。type 仅支持 openai_compatible / anthropic；baseUrl 需为 http(s) 地址。凭证（credential）只写不读，创建后无法再查看。创建成功后会尽力向上游拉取一次模型清单并自动注册（失败不影响创建），可能产生延迟。 |
| `provider_delete` | 删除供应商，并连同其下全部模型一并删除，不可恢复。若其下模型仍被场景版本引用则拒绝删除（返回冲突错误），此时只能停用（provider_set_status）。 |
| `provider_get` | 查看供应商详情（不含凭证，仅返回 credentialConfigured）。 |
| `provider_list` | 列出模型供应商。凭证只写不读，仅返回 credentialConfigured 表示是否已配置。支持 keyword（匹配名称或 baseUrl，不区分大小写）、status、type 过滤。 |
| `provider_set_status` | 启用或停用供应商（status: active / disabled）。停用后其模型不再可用于新建与同步。 |
| `provider_sync_models` | 从供应商上游拉取模型清单并注册本地尚不存在的模型（已存在的不改动）。注意：会向上游发起真实请求，可能产生延迟甚至费用；供应商需处于启用状态。返回 added（新增数）与 existing（已存在数）。 |
| `provider_update` | 修改供应商名称、baseUrl 与凭证；type 不可修改。credential 留空或省略表示不修改凭证。修改后会尽力向上游拉取一次模型清单并注册新模型，可能产生延迟。 |

### LLM（模型）

| 工具 | 说明 |
| --- | --- |
| `model_create` | 在指定供应商下注册模型（供应商需启用；同一供应商下 modelId 唯一）。defaultParams 为模型级默认调用参数，场景版本同名参数优先。 |
| `model_delete` | 删除模型，不可恢复。模型已被场景版本引用时拒绝删除（返回冲突错误），只能停用（model_set_status）；该规则由系统保证。 |
| `model_list` | 分页列出模型，可通过 providerId 过滤到某个供应商。含单价 pricing 与默认调用参数 defaultParams。支持 keyword（匹配显示名或上游标识 modelId）、status、capability（需含该能力标签）过滤；pageSize 默认 50，最大 200。返回 total、page、pageSize 与 items。 |
| `model_set_status` | 启用或停用模型（status: active / disabled）。停用会影响正在使用该模型的场景，请先确认。 |
| `model_test` | 测试模型连通性：向上游发送一条极短真实请求（"hi"，max_tokens=16），验证 baseUrl、凭证与模型标识。注意：会产生真实的上游调用，可能产生少量费用与延迟（最长约 30 秒）。上游失败不视为工具错误，返回 ok=false 与 message。 |
| `model_update` | 修改模型（providerId 与 modelId 不可改）。name、contextLength、capabilities 为整体覆盖，省略即视为空值/0；defaultParams 与 pricing 省略表示保持不变，defaultParams 传 {} 表示清空。 |

### 调用日志

| 工具 | 说明 |
| --- | --- |
| `call_log_get` | 查看调用日志详情（只读），含输入变量、渲染后提示词、请求与响应。用 `id`（日志 ID）或 `traceId`（响应头 `X-Trace-Id`）二选一定位；traceId 命中多条时返回最新一条，并在 `traceMatches` 给出条数。正文超过 32KB 会被截断并标注 `truncated` / `truncatedFields`。 |
| `call_log_search` | 检索当前工作空间的调用日志（只读，列表项不含请求/响应正文）。不传时间范围则查全部；显式给出 from 时，from~to 跨度最大 30 天。pageSize 默认 20，最大 500。返回 total、page、pageSize 与 items。 |

### 虚拟密钥

| 工具 | 说明 |
| --- | --- |
| `api_key_create` | 创建虚拟密钥。完整 Key 仅在本次结果的 key 字段中返回一次，请立即保存 key，之后无法再次获取（api_key_get/list 只返回脱敏值）。sceneWhitelist 中的场景编码必须存在于当前工作空间。 |
| `api_key_delete` | 删除虚拟密钥，不可恢复，使用该 Key 的调用方将立即鉴权失败。 |
| `api_key_get` | 查看虚拟密钥详情。仅返回脱敏值 keyMasked，完整 Key 只在创建时返回一次。 |
| `api_key_list` | 分页列出当前工作空间的虚拟密钥（API Key）。仅返回脱敏值 keyMasked，不含完整 Key。支持 keyword（按名称）、status 过滤；pageSize 默认 50，最大 200。返回 total、page、pageSize 与 items。 |
| `api_key_set_status` | 启用或停用虚拟密钥（status: active / disabled）。停用即时生效：该密钥随后调用网关将鉴权失败。 |
| `api_key_update` | 修改虚拟密钥的名称、过期时间与场景白名单（整体覆盖：省略 expireAt 表示取消过期，省略 sceneWhitelist 表示不限制场景）。仅返回脱敏值，不改变 Key 本身。 |

### 工作空间

| 工具 | 说明 |
| --- | --- |
| `workspace_create` | 创建工作空间（仅超级管理员）。code 为 2~63 位小写字母、数字、下划线或连字符，且以字母或数字开头，创建后不可修改；code 已存在会报错。 |
| `workspace_delete` | 删除工作空间（软删除：空间数据保留但不可达，令牌随之失效）。需超级管理员或该空间管理员；必须传入 confirmCode 且等于该空间的 code，否则拒绝。 |
| `workspace_current` | 查询令牌绑定的当前工作空间、当前用户身份与此人在该空间的权限（canManage）。场景、调用日志、虚拟密钥等未带 workspaceId 的工具都作用于该空间。返回 workspace、canManage、user、token，一次调用即可确认操作空间是否正确。 |
| `workspace_get` | 获取指定工作空间详情（需可访问该空间；无权访问的空间表现为不存在）。返回 current 标明是否为令牌绑定的当前空间。 |
| `workspace_invitation_create` | 按邮箱邀请成员加入工作空间并发送邀请邮件（需超级管理员或该空间管理员）。该邮箱已有待处理邀请时视为重发；已是成员会报错。出于安全，结果不返回邀请链接，仅返回邀请状态与邮件是否发送成功。 |
| `workspace_invitation_list` | 列出工作空间待处理邀请（需超级管理员或该空间管理员）。结果不含邀请链接或令牌。支持 keyword（按邮箱）、role 过滤。 |
| `workspace_invitation_resend` | 重发邀请（刷新有效期并重新发送邮件，旧链接失效；需超级管理员或该空间管理员）。结果不返回邀请链接。 |
| `workspace_invitation_revoke` | 撤销待处理邀请（需超级管理员或该空间管理员）。 |
| `workspace_list` | 列出当前令牌用户可见的工作空间（超级管理员为全部，其余为已加入的），并附带该用户在各空间的角色（super/admin/member）。支持 keyword（code/name）、role 过滤。current 为 true 的是令牌绑定的当前空间：场景、模型、密钥等未带工作空间参数的工具都作用于它。 |
| `workspace_member_list` | 列出工作空间成员及其角色（需可访问该空间）。支持 keyword（用户名/显示名/邮箱）、role、status 过滤。 |
| `workspace_member_remove` | 移除工作空间成员。需超级管理员或该空间管理员；不能移除自己。 |
| `workspace_member_set_role` | 调整工作空间成员角色（admin/member）。需超级管理员或该空间管理员；不能修改自己的角色。 |
| `workspace_update` | 修改工作空间名称（code 不可改）。需超级管理员或该空间管理员。 |
