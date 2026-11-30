package http

import (
	"encoding/json"
	"strings"
)

// anthropicOnlyFields 只在 Anthropic Messages 协议存在、chat/completions 不认识的请求字段：
// 已被转换或无对应语义，不透传给上游（其余字段一律原样透传）。
var anthropicOnlyFields = []string{
	"model", "system", "messages", "stream", "debug", "biz_id",
	"tools", "tool_choice", "stop_sequences", "thinking", "metadata",
	"mcp_servers", "container", "service_tier", "context_management",
}

// anthropicExtra 把 Anthropic 请求体中除消息外的字段转换为 chat/completions 的对应字段，其余字段原样透传。
func anthropicExtra(raw map[string]any) map[string]any {
	if raw == nil {
		return nil
	}
	out := make(map[string]any, len(raw))
	for k, v := range raw {
		out[k] = v
	}
	for _, k := range anthropicOnlyFields {
		delete(out, k)
	}
	if v, ok := raw["stop_sequences"]; ok {
		out["stop"] = v
	}
	if md, ok := raw["metadata"].(map[string]any); ok {
		if u, ok := md["user_id"]; ok {
			out["user"] = u
		}
	}
	tools := anthropicChatTools(raw["tools"])
	if len(tools) == 0 {
		return out
	}
	out["tools"] = tools
	tc, _ := raw["tool_choice"].(map[string]any)
	switch tc["type"] {
	case "any":
		out["tool_choice"] = "required"
	case "none":
		out["tool_choice"] = "none"
	case "tool":
		out["tool_choice"] = map[string]any{"type": "function", "function": map[string]any{"name": tc["name"]}}
	case "auto":
		out["tool_choice"] = "auto"
	}
	if off, _ := tc["disable_parallel_tool_use"].(bool); off {
		out["parallel_tool_calls"] = false
	}
	return out
}

// anthropicChatTools 把 Anthropic 的自定义工具转为 chat 的 function 工具；
// web_search 等服务端内置工具在 chat 协议中没有对应物，忽略。
func anthropicChatTools(v any) []any {
	list, _ := v.([]any)
	out := make([]any, 0, len(list))
	for _, it := range list {
		t, ok := it.(map[string]any)
		if !ok {
			continue
		}
		if typ, _ := t["type"].(string); typ != "" && typ != "custom" {
			continue
		}
		fn := map[string]any{"name": t["name"], "parameters": t["input_schema"]}
		if fn["parameters"] == nil {
			fn["parameters"] = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		if d, ok := t["description"]; ok {
			fn["description"] = d
		}
		out = append(out, map[string]any{"type": "function", "function": fn})
	}
	return out
}

// anthropicToChat 把 Anthropic 的 messages 转为 chat 消息：
// text → text 片段，image → image_url，document → file，assistant 的 tool_use → tool_calls，user 的 tool_result → tool 消息；thinking 等块忽略。
func anthropicToChat(msgs []ChatMessage) []ChatMessage {
	out := make([]ChatMessage, 0, len(msgs))
	for _, m := range msgs {
		blocks, ok := m.Content.([]any)
		if !ok {
			out = append(out, newChatMessage(m.Role, m.Content)) // 字符串或 JSON 对象
			continue
		}
		out = append(out, anthropicBlocksToChat(m.Role, blocks)...)
	}
	return out
}

func anthropicBlocksToChat(role string, blocks []any) []ChatMessage {
	var parts, results []any
	var calls []any
	for _, b := range blocks {
		blk, ok := b.(map[string]any)
		if !ok {
			continue
		}
		switch blk["type"] {
		case "text":
			parts = append(parts, map[string]any{"type": "text", "text": blk["text"]})
		case "image":
			if url := anthropicImageURL(blk["source"]); url != "" {
				part := map[string]any{"type": "image_url", "image_url": map[string]any{"url": url}}
				if src, ok := blk["x_source_url"]; ok {
					part["x_source_url"] = src
				}
				parts = append(parts, part)
			}
		case "document":
			if part := anthropicDocumentPart(blk); part != nil {
				parts = append(parts, part)
			}
		case "tool_use":
			args, _ := json.Marshal(blk["input"])
			if blk["input"] == nil {
				args = []byte("{}")
			}
			calls = append(calls, map[string]any{
				"id": blk["id"], "type": "function",
				"function": map[string]any{"name": blk["name"], "arguments": string(args)},
			})
		case "tool_result":
			results = append(results, blk)
		}
	}
	var out []ChatMessage
	for _, r := range results { // tool_result 先于同条消息中的其余用户内容
		blk := r.(map[string]any)
		content := anthropicResultText(blk["content"])
		out = append(out, ChatMessage{Role: "tool", Content: content, Raw: map[string]any{
			"role": "tool", "tool_call_id": blk["tool_use_id"], "content": content,
		}})
	}
	if role == "assistant" {
		text := textOfParts(parts)
		if len(calls) == 0 && text == "" {
			return out
		}
		msg := ChatMessage{Role: role, Content: text, Raw: map[string]any{"role": role, "content": text}}
		if len(calls) > 0 {
			msg.Raw["tool_calls"] = calls
			if text == "" {
				msg.Raw["content"] = nil
			}
		}
		return append(out, msg)
	}
	if len(parts) > 0 {
		out = append(out, newChatMessage(role, parts))
	}
	return out
}

func textOfParts(parts []any) string {
	var sb strings.Builder
	for _, p := range parts {
		if m, ok := p.(map[string]any); ok {
			if t, ok := m["text"].(string); ok {
				sb.WriteString(t)
			}
		}
	}
	return sb.String()
}

// anthropicImageURL 把 image 块的 source 转为 chat 的 image_url（base64 转为 data URL）。
func anthropicImageURL(src any) string {
	m, _ := src.(map[string]any)
	switch m["type"] {
	case "base64":
		mt, _ := m["media_type"].(string)
		data, _ := m["data"].(string)
		return "data:" + mt + ";base64," + data
	case "url":
		u, _ := m["url"].(string)
		return u
	}
	return ""
}

// anthropicDocumentPart 把 document 块转为 chat 的 file 片段：base64 转为 data URL，url 来源放入 file_url。
func anthropicDocumentPart(blk map[string]any) map[string]any {
	src, _ := blk["source"].(map[string]any)
	file := map[string]any{}
	switch src["type"] {
	case "base64":
		mt, _ := src["media_type"].(string)
		data, _ := src["data"].(string)
		file["file_data"] = "data:" + mt + ";base64," + data
	case "url":
		file["file_url"] = src["url"]
	default:
		return nil
	}
	if t, ok := blk["title"]; ok {
		file["filename"] = t
	}
	part := map[string]any{"type": "file", "file": file}
	if s, ok := blk["x_source_url"]; ok {
		part["x_source_url"] = s
	}
	return part
}

// anthropicResultText tool_result 的 content：字符串，或 text 块数组（取文本拼接）。
func anthropicResultText(c any) string {
	switch v := c.(type) {
	case nil:
		return ""
	case string:
		return v
	case []any:
		return textOfParts(v)
	}
	b, _ := json.Marshal(c)
	return string(b)
}
