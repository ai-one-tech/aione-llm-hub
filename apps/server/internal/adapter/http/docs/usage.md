# AiOne LLM Hub 使用说明

AiOne LLM Hub 是一个 LLM 网关：把「提示词模板 + 模型 + 调用参数」封装成**场景（Scene）**，调用方只需用**虚拟密钥**和 **sceneCode** 调用，即可通过 OpenAI 或 Anthropic 协议使用，无需关心上游供应商、重试与降级。

> 本文档面向开发者与 AI Agent。所有地址均基于当前访问域名生成。

## 1. 基础信息

| 协议 | base_url | 鉴权请求头 |
| --- | --- | --- |
| OpenAI | `{{BASE_URL}}/v1` | `Authorization: Bearer <API_KEY>` |
| Anthropic | `{{BASE_URL}}` （不带 /v1，SDK 会自动拼接 /v1/messages） | `x-api-key: <API_KEY>`（也支持 `Authorization: Bearer <API_KEY>`） |

- `<API_KEY>`：在管理端「虚拟密钥」页面创建。
- `model` 字段填写 **sceneCode**（场景编码），而不是上游模型名；需要指定版本时写成 `sceneCode@v<版本号>`（如 `greet@v2`）。
- 场景分两种类型（创建后不可修改）：**推理场景**（`chat`）用于对话端点，**嵌入场景**（`embedding`）只能用于 `/v1/embeddings`；类型用错会返回 400。
- 设置 `stream=true` 时以 SSE 流式返回；traceId 见响应头 `X-Trace-Id`。
- 可选 `biz_id`（或请求头 `X-Biz-Id`）关联业务 ID；`debug=true` 时响应附带发给上游的请求参数。

## 2. 调用端点

### OpenAI 协议

| 方法 | 地址 | 说明 |
| --- | --- | --- |
| POST | `{{BASE_URL}}/v1/chat/completions` | 对话调用，兼容 OpenAI Chat Completions |
| POST | `{{BASE_URL}}/v1/responses` | 对话调用，兼容 OpenAI Responses |
| POST | `{{BASE_URL}}/v1/embeddings` | 向量嵌入，兼容 OpenAI Embeddings（仅限嵌入场景，请求体原样透传） |
| GET | `{{BASE_URL}}/v1/models` | 当前虚拟密钥可调用的 sceneCode 列表（含 `task_type`：`chat` 推理 / `embedding` 嵌入） |

### Anthropic 协议

| 方法 | 地址 | 说明 |
| --- | --- | --- |
| POST | `{{BASE_URL}}/v1/messages` | 对话调用，兼容 Anthropic Messages |

### 其他

| 方法 | 地址 | 说明 |
| --- | --- | --- |
| GET | `{{BASE_URL}}/healthz` | 健康检查 |
| GET | `{{BASE_URL}}/swagger/index.html` | Swagger 接口文档（仅在服务端开启时可用） |
| GET | `{{BASE_URL}}/docs/usage.md` | 本文档（无需登录） |

## 3. 如何使用场景

1. 在管理端创建场景，得到 `sceneCode`；场景下的每次新增都会生成一个**版本**（修改则原地更新该版本），激活后的版本对外生效，可随时回退。
2. 场景版本包含：提示词模板（messages）、变量定义、主模型与可选的降级模型、超时与重试次数、调用参数（temperature 等）。
3. 调用方把 `model` 设为 sceneCode（取生效版本）或 `sceneCode@v<版本号>`（指定版本，见下文「指定版本调用」），并把**模板变量**放在最后一条 `user` 消息里（JSON 对象，见下节）。
4. 网关渲染模板 → 调用主模型 → 失败时按配置重试 / 降级到备用模型 → 返回结果。

### 指定版本调用（`sceneCode@vN`）

`model` 默认取场景**生效版本**。在 sceneCode 后追加 `@v<版本号>` 可指定版本，常用于测试尚未激活的新版本，或灰度对比：

| model | 含义 |
| --- | --- |
| `greet` | 生效版本 |
| `greet@v3` | 版本号为 3 的版本（无需已激活；已归档的版本不可调用） |

- 版本号即管理端场景详情中的 `v1`、`v2`……，`@` 之后必须是 `v` + 正整数，否则返回 400；版本不存在或已归档返回 404。
- 适用于所有调用端点（Chat Completions、Responses、Messages、Embeddings）；`GET {{BASE_URL}}/v1/models/greet@v3` 返回该版本的变量定义。
- 虚拟密钥的场景白名单只按 sceneCode 判断，不区分版本；调用日志中的 sceneCode 为不含后缀的编码，版本记录在 `version_no`。
- 指定版本的调用不走生效版本缓存，版本被原地修改后立即生效。

### 最简调用（OpenAI Chat Completions）

```bash
curl -X POST '{{BASE_URL}}/v1/chat/completions' \
  -H 'Authorization: Bearer <API_KEY>' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "<sceneCode>",
    "messages": [{"role": "user", "content": "{\"name\": \"张三\", \"lang\": \"中文\"}"}]
  }'
```

### Python（OpenAI SDK）

```python
from openai import OpenAI

client = OpenAI(base_url="{{BASE_URL}}/v1", api_key="<API_KEY>")
resp = client.chat.completions.create(
    model="<sceneCode>",
    messages=[{"role": "user", "content": '{"name": "张三", "lang": "中文"}'}],
)
print(resp.choices[0].message.content)
```

### Responses 协议

```bash
curl -X POST '{{BASE_URL}}/v1/responses' \
  -H 'Authorization: Bearer <API_KEY>' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "<sceneCode>",
    "input": [{"role": "user", "content": "{\"name\": \"张三\"}"}]
  }'
```

- `input` 可为文本或消息数组（content 为文本、`input_text` 片段数组或 JSON 对象）。
- 非流式返回 `response` 对象；`stream=true` 时返回 `response.*` SSE 事件。
- SDK：`client.responses.create(model="<sceneCode>", input=...)`，base_url 同为 `{{BASE_URL}}/v1`。

### Anthropic Messages 协议

```bash
curl -X POST '{{BASE_URL}}/v1/messages' \
  -H 'x-api-key: <API_KEY>' \
  -H 'anthropic-version: 2023-06-01' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "<sceneCode>",
    "max_tokens": 1024,
    "messages": [{"role": "user", "content": "{\"name\": \"张三\"}"}]
  }'
```

- `content` 可为文本、`text` 块数组或 JSON 对象；顶层 `system` 可为文本或 `text` 块数组。
- 非流式返回 `message` 对象；`stream=true` 时返回 `message_start`、`content_block_delta`、`message_stop` 等 SSE 事件。
- 错误为 Anthropic 格式（`{"type":"error","error":{...}}`）。
- Anthropic SDK：`base_url="{{BASE_URL}}"`；Claude Code 设置 `ANTHROPIC_BASE_URL={{BASE_URL}}` 即可。

### Embeddings 协议（嵌入场景）

嵌入场景没有提示词模板与变量，只配置主模型、可选降级模型、超时与重试次数；调用时请求体**原样透传**给上游，仅把 `model` 由 sceneCode 换成上游真实模型名，响应原样返回。

```bash
curl -X POST '{{BASE_URL}}/v1/embeddings' \
  -H 'Authorization: Bearer <API_KEY>' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "<sceneCode>",
    "input": ["第一段文本", "第二段文本"]
  }'
```

```python
from openai import OpenAI

client = OpenAI(base_url="{{BASE_URL}}/v1", api_key="<API_KEY>")
resp = client.embeddings.create(model="<sceneCode>", input=["第一段文本", "第二段文本"])
print(len(resp.data), len(resp.data[0].embedding))
```

- `model` 填**嵌入场景**的 sceneCode；`input` 可为字符串、字符串数组或 token 数组，`dimensions`、`encoding_format` 等其余字段原样透传。
- 可用 `GET {{BASE_URL}}/v1/models` 查看各场景的 `task_type`，`embedding` 的才能调用本端点。
- 主模型失败时按版本配置重试 / 降级到备用模型；traceId 见响应头 `X-Trace-Id`，每次调用都会写入调用日志。
- 仅支持 OpenAI 兼容类型的供应商；不支持 `stream`。可选 `biz_id`（或请求头 `X-Biz-Id`）关联业务 ID。

## 4. 提示词模板与变量

> 本节仅适用于**推理场景**；嵌入场景没有模板与变量。

### 模板语法

场景的提示词模板是一组消息，每条消息有 `role`（`system` / `user` / `assistant`）和 `content`。在 content 中用 `{{变量名}}` 引用变量：

```json
[
  {"role": "system", "content": "你是一名翻译，目标语言：{{lang}}。"},
  {"role": "user", "content": "请翻译：{{text}}"}
]
```

- 变量名以字母或下划线开头，由字母、数字、下划线组成；支持用点分隔的路径引用嵌套对象，如 `{{user.name}}`。
- `{{ name }}` 两侧允许有空格。
- 模板中使用的变量必须在变量定义中**声明**，否则保存版本时会报错。

### 变量定义

每个变量包含：

| 字段 | 说明 |
| --- | --- |
| `name` | 变量名，同模板中的写法，同一版本内不可重复 |
| `required` | 是否必填 |
| `default` | 默认值；调用方未传该变量时使用 |
| `description` | 变量说明，便于调用方理解 |

### 调用时如何传变量

- 把变量放在**最后一条 `user` 消息**的 content 中，内容为一个 **JSON 对象**，键为变量名：

  ```json
  {"lang": "英文", "text": "你好，世界", "user": {"name": "张三"}}
  ```

- 取值规则：先按完整变量名（含点）取值，取不到再按点路径逐层取嵌套对象。
- 未传的变量使用 `default`；既未传又无默认值时：必填变量会报错「缺少必填变量: xxx」，非必填变量按空字符串替换。
- 值为对象、数组、数字等非字符串类型时，会序列化为 JSON 文本后替换。
- 若最后一条 `user` 消息**不是 JSON 对象**（普通文本），则**不渲染模板**，请求中的消息原样传给上游模型。
- 除 `model`、消息 / `input` / `system` / `instructions`、`stream`、`biz_id`、`debug` 外，其余请求参数的处理因协议而异：Chat Completions 会透传 `tools`、`tool_choice` 等字段（与场景调用参数同名的字段以场景配置为准）；Responses 与 Messages 协议会忽略 temperature、max_tokens 等参数，以场景配置为准。

### 编写提示词模板的建议

1. 把稳定不变的指令放在 `system` 消息，把每次调用变化的内容抽成变量放在 `user` 消息。
2. 为每个变量写清 `description`，并为可省略的变量设置 `default`，让调用方（含 AI Agent）知道该传什么。
3. 需要传入结构化数据时，直接传嵌套对象，用 `{{a.b}}` 引用，或整体传入后由模板以 JSON 文本呈现。
4. 先在管理端「Playground」或场景详情页调试通过，再激活版本。

## 5. 给 AI Agent 的调用清单

1. 向使用者获取 `<API_KEY>` 与 `sceneCode`（需要测试特定版本时用 `sceneCode@v<版本号>` 作为 `model`）；不知道 sceneCode 时先 `GET {{BASE_URL}}/v1/models`，并按 `task_type` 选择：`chat` 走对话端点，`embedding` 走 `/v1/embeddings`（直接传 OpenAI 格式的 `input`，无需变量）。
2. （推理场景）根据场景的变量定义，构造一个 JSON 对象（键 = 变量名）。
3. （推理场景）把该 JSON 对象序列化为字符串，作为最后一条 `user` 消息的 content。
4. 按所用协议的 base_url 与鉴权头发起请求；出错时查看响应头 `X-Trace-Id` 便于排查。

## 6. 通过 MCP 管理 LLM Hub

除调用模型外，AI Agent 也可以通过 MCP 端点 `{{BASE_URL}}/mcp` 管理场景、供应商与模型、虚拟密钥、调用日志与工作空间。需要使用**MCP 管理令牌**（`mcp_` 开头，在管理端「MCP 令牌」页创建），不能使用 `gw_` 虚拟密钥：

```
POST {{BASE_URL}}/mcp
Authorization: Bearer <MCP_TOKEN>
Content-Type: application/json

{"jsonrpc":"2.0","id":1,"method":"tools/list"}
```
