package http

import "encoding/json"

// responsesOnlyFields 只在 Responses 协议存在、chat/completions 不认识的请求字段：
// 已被转换或无对应语义，不透传给上游（其余字段一律原样透传）。
var responsesOnlyFields = []string{
	"model", "input", "instructions", "stream", "debug", "biz_id",
	"include", "previous_response_id", "truncation", "background", "conversation",
	"max_tool_calls", "prompt", "text", "reasoning", "tools", "tool_choice", "max_output_tokens",
}

// responsesExtra 把 Responses 请求体中除输入外的字段转换为 chat/completions 的对应字段，其余字段原样透传。
func responsesExtra(raw map[string]any) map[string]any {
	if raw == nil {
		return nil
	}
	out := make(map[string]any, len(raw))
	for k, v := range raw {
		out[k] = v
	}
	for _, k := range responsesOnlyFields {
		delete(out, k)
	}
	if v, ok := raw["max_output_tokens"]; ok {
		if _, set := out["max_tokens"]; !set {
			out["max_tokens"] = v
		}
	}
	if tools := chatTools(raw["tools"]); len(tools) > 0 {
		out["tools"] = tools
		if tc := chatToolChoice(raw["tool_choice"]); tc != nil {
			out["tool_choice"] = tc
		}
	}
	if txt, ok := raw["text"].(map[string]any); ok {
		if f, ok := txt["format"].(map[string]any); ok {
			switch f["type"] {
			case "json_schema":
				js := map[string]any{}
				for _, k := range []string{"name", "description", "schema", "strict"} {
					if v, ok := f[k]; ok {
						js[k] = v
					}
				}
				out["response_format"] = map[string]any{"type": "json_schema", "json_schema": js}
			case "json_object":
				out["response_format"] = map[string]any{"type": "json_object"}
			}
		}
		if v, ok := txt["verbosity"]; ok {
			out["verbosity"] = v
		}
	}
	if r, ok := raw["reasoning"].(map[string]any); ok {
		if v, ok := r["effort"]; ok {
			out["reasoning_effort"] = v
		}
	}
	return out
}

// chatTools 把 Responses 的 function 工具（扁平结构）转为 chat 的嵌套结构；
// web_search 等内置工具在 chat 协议中没有对应物，忽略。
func chatTools(v any) []any {
	list, _ := v.([]any)
	out := make([]any, 0, len(list))
	for _, it := range list {
		t, ok := it.(map[string]any)
		if !ok {
			continue
		}
		if typ, _ := t["type"].(string); typ != "function" {
			continue
		}
		if _, nested := t["function"]; nested {
			out = append(out, t)
			continue
		}
		fn := make(map[string]any, len(t))
		for k, val := range t {
			if k != "type" {
				fn[k] = val
			}
		}
		out = append(out, map[string]any{"type": "function", "function": fn})
	}
	return out
}

// chatToolChoice 转换 tool_choice：字符串（auto/none/required）原样；指定函数转为嵌套结构；其余无对应物返回 nil。
func chatToolChoice(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	if typ, _ := m["type"].(string); typ != "function" {
		return nil
	}
	if _, nested := m["function"]; nested {
		return m
	}
	return map[string]any{"type": "function", "function": map[string]any{"name": m["name"]}}
}

// newChatMessage 构造携带完整原始字段的消息。
func newChatMessage(role string, content any) ChatMessage {
	return ChatMessage{Role: role, Content: content, Raw: map[string]any{"role": role, "content": content}}
}

// responsesMessage 把 Responses 的 message 条目转为 chat 消息：input_text / output_text → text，input_image → image_url，input_file → file；其余类型（音频、视频等）原样保留。
func responsesMessage(role string, content any) ChatMessage {
	parts, ok := content.([]any)
	if !ok {
		return newChatMessage(role, content) // 字符串或 JSON 对象
	}
	converted := chatParts(parts)
	if role == "assistant" { // assistant 的 content 部分上游多只接受字符串
		text, _ := textOf(converted)
		return newChatMessage(role, text)
	}
	return newChatMessage(role, converted)
}

func chatParts(parts []any) []any {
	out := make([]any, 0, len(parts))
	for _, p := range parts {
		m, ok := p.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := m["type"].(string)
		switch typ {
		case "input_text", "output_text", "text":
			out = append(out, map[string]any{"type": "text", "text": m["text"]})
		case "refusal":
			out = append(out, map[string]any{"type": "text", "text": m["refusal"]})
		case "input_image":
			url, _ := m["image_url"].(string)
			img := map[string]any{"url": url}
			if d, ok := m["detail"]; ok {
				img["detail"] = d
			}
			part := map[string]any{"type": "image_url", "image_url": img}
			if src, ok := m["x_source_url"]; ok { // 网关扩展：媒体原始地址
				part["x_source_url"] = src
			}
			out = append(out, part)
		case "input_file":
			file := map[string]any{}
			for _, k := range []string{"file_data", "file_id", "file_url", "filename"} {
				if v, ok := m[k]; ok {
					file[k] = v
				}
			}
			part := map[string]any{"type": "file", "file": file}
			if src, ok := m["x_source_url"]; ok {
				part["x_source_url"] = src
			}
			out = append(out, part)
		default: // input_audio、video_url 等：网关不认识的片段原样交给上游，不静默丢弃
			out = append(out, m)
		}
	}
	return out
}

// appendToolCall 把 function_call 条目并入 chat 的 assistant.tool_calls：
// 紧跟在 assistant 消息之后的合并到同一条消息，否则新起一条 assistant 消息。
func appendToolCall(msgs []ChatMessage, item map[string]any) []ChatMessage {
	args, _ := item["arguments"].(string)
	call := map[string]any{
		"id": item["call_id"], "type": "function",
		"function": map[string]any{"name": item["name"], "arguments": args},
	}
	if n := len(msgs); n > 0 && msgs[n-1].Role == "assistant" {
		last := &msgs[n-1]
		if last.Raw == nil {
			last.Raw = map[string]any{"role": "assistant", "content": last.Content}
		}
		calls, _ := last.Raw["tool_calls"].([]any)
		last.Raw["tool_calls"] = append(calls, call)
		return msgs
	}
	return append(msgs, ChatMessage{Role: "assistant", Raw: map[string]any{
		"role": "assistant", "content": nil, "tool_calls": []any{call},
	}})
}

// toolOutputMessage 把 function_call_output 条目转为 chat 的 tool 消息。
func toolOutputMessage(item map[string]any) ChatMessage {
	content, ok := item["output"].(string)
	if !ok {
		b, _ := json.Marshal(item["output"])
		content = string(b)
	}
	return ChatMessage{Role: "tool", Content: content, Raw: map[string]any{
		"role": "tool", "tool_call_id": item["call_id"], "content": content,
	}}
}
