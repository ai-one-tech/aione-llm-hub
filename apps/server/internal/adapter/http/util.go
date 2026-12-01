package http

import (
	"bytes"
	"encoding/json"

	"aione-llm-hub/server/internal/pkg/secret"
)

func newID(prefix string) string {
	s, err := secret.RandomHex(12)
	if err != nil {
		s = "000000000000000000000000"
	}
	return prefix + s
}

// sseData 提取 SSE 事件的 data 载荷（多行以换行连接）。
func sseData(ev []byte) []byte {
	var parts [][]byte
	for _, line := range bytes.Split(ev, []byte("\n")) {
		line = bytes.TrimRight(line, "\r")
		if bytes.HasPrefix(line, []byte("data:")) {
			parts = append(parts, bytes.TrimSpace(line[5:]))
		}
	}
	return bytes.Join(parts, []byte("\n"))
}

// newChatMessage 构造携带完整原始字段的消息。
func newChatMessage(role string, content any) ChatMessage {
	return ChatMessage{Role: role, Content: content, Raw: map[string]any{"role": role, "content": content}}
}

// ---- 上游 chat completion / chunk 的解析结构（Anthropic 入口把它转换为 Anthropic 响应） ----

type chatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	PromptDetails    struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionDetails struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

type chatToolCall struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// chatPayload 上游统一输出的 chat completion / chunk 的并集。
type chatPayload struct {
	ID      string `json:"id"`
	TraceID string `json:"trace_id"`
	Model   string `json:"model"`
	Created int64  `json:"created"`
	Choices []struct {
		Message struct {
			Content          string         `json:"content"`
			ReasoningContent string         `json:"reasoning_content"`
			ToolCalls        []chatToolCall `json:"tool_calls"`
		} `json:"message"`
		Delta struct {
			Content          string         `json:"content"`
			ReasoningContent string         `json:"reasoning_content"`
			ToolCalls        []chatToolCall `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *chatUsage      `json:"usage"`
	Error json.RawMessage `json:"error"`
	Debug json.RawMessage `json:"debug"`
}
