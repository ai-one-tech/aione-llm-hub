package provider

import (
	"encoding/json"
	"strings"

	"aione-llm-hub/server/internal/usecase/port"
)

// respUsage Responses 协议的 token 用量。
type respUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
	InputDetails struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"input_tokens_details"`
}

func (u *respUsage) toPort() *port.Usage {
	if u == nil {
		return nil
	}
	o := &oaiUsage{PromptTokens: u.InputTokens, CompletionTokens: u.OutputTokens, TotalTokens: u.TotalTokens}
	o.PromptTokensDetails.CachedTokens = u.InputDetails.CachedTokens
	return o.toPort()
}

// respObject Responses 协议的 response 对象（仅旁路解析所需字段）。
type respObject struct {
	Output []struct {
		Type    string `json:"type"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"output"`
	Usage *respUsage `json:"usage"`
}

// text 拼接所有 message 输出项中的 output_text。
func (r *respObject) text() string {
	var sb strings.Builder
	for _, o := range r.Output {
		if o.Type != "message" {
			continue
		}
		for _, c := range o.Content {
			if c.Type == "output_text" {
				sb.WriteString(c.Text)
			}
		}
	}
	return sb.String()
}

// observeResponses 旁路解析 Responses 流事件：文本增量累积内容，终结事件携带 usage；失败不影响转发。
func (s *openAIStream) observeResponses(data []byte) {
	var e struct {
		Type     string      `json:"type"`
		Delta    string      `json:"delta"`
		Response *respObject `json:"response"`
	}
	if json.Unmarshal(data, &e) != nil {
		return
	}
	switch e.Type {
	case "response.output_text.delta":
		s.content.WriteString(e.Delta)
	case "response.completed", "response.incomplete":
		if e.Response != nil {
			if u := e.Response.Usage.toPort(); u != nil {
				s.usage = u
			}
		}
	}
}
