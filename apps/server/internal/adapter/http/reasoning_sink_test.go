package http

import (
	"strings"
	"testing"
)

func chunk(delta string) []byte {
	return []byte(`data: {"model":"up","choices":[{"delta":` + delta + `}]}` + "\n\n")
}

func TestAnthropicSinkStreamReasoning(t *testing.T) {
	inner, w := newTestSink(t)
	s := newAnthropicSink(inner, "scene")
	_ = s.BeginStream()
	_ = s.WriteEvent(chunk(`{"reasoning_content":"想"}`))
	_ = s.WriteEvent(chunk(`{"reasoning_content":"想"}`))
	_ = s.WriteEvent(chunk(`{"content":"答"}`))
	_ = s.WriteEvent([]byte("data: [DONE]\n\n"))
	out := w.Body.String()
	for _, want := range []string{
		`"content_block":{"signature":"","thinking":"","type":"thinking"}`,
		`"delta":{"thinking":"想","type":"thinking_delta"}`,
		`"delta":{"text":"答","type":"text_delta"}`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %s\n%s", want, out)
		}
	}
	if strings.Count(out, `"type":"thinking"`) != 1 || strings.Index(out, "thinking_delta") > strings.Index(out, "text_delta") {
		t.Errorf("thinking 块应只开一次且先于文本: %s", out)
	}
}

func TestAnthropicSinkNonStreamReasoning(t *testing.T) {
	inner, w := newTestSink(t)
	_ = newAnthropicSink(inner, "scene").WriteJSON(200, []byte(`{"choices":[{"message":{"content":"答","reasoning_content":"想"},"finish_reason":"stop"}]}`))
	out := w.Body.String()
	if !strings.Contains(out, `"thinking":"想"`) || strings.Index(out, `"type":"thinking"`) > strings.Index(out, `"type":"text"`) {
		t.Errorf("thinking 块应在文本之前: %s", out)
	}
}

func TestResponsesSinkStreamReasoning(t *testing.T) {
	inner, w := newTestSink(t)
	s := newResponsesSink(inner, "scene")
	_ = s.BeginStream()
	_ = s.WriteEvent(chunk(`{"reasoning_content":"想"}`))
	_ = s.WriteEvent(chunk(`{"content":"答"}`))
	_ = s.WriteEvent([]byte("data: [DONE]\n\n"))
	out := w.Body.String()
	for _, want := range []string{
		"event: response.reasoning_summary_part.added",
		"event: response.reasoning_summary_text.delta",
		"event: response.reasoning_summary_text.done",
		"event: response.reasoning_summary_part.done",
		"event: response.output_text.delta",
		`"type":"reasoning"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %s\n%s", want, out)
		}
	}
}

func TestResponsesSinkNonStreamReasoning(t *testing.T) {
	inner, w := newTestSink(t)
	_ = newResponsesSink(inner, "scene").WriteJSON(200, []byte(`{"choices":[{"message":{"content":"答","reasoning_content":"想"},"finish_reason":"stop"}],"usage":{"completion_tokens":5,"completion_tokens_details":{"reasoning_tokens":3}}}`))
	out := w.Body.String()
	if !strings.Contains(out, `"type":"reasoning"`) || !strings.Contains(out, `"reasoning_tokens":3`) {
		t.Errorf("应输出 reasoning 项与 reasoning_tokens: %s", out)
	}
}
