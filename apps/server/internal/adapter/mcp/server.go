// Package mcp 实现 MCP（Model Context Protocol）服务端：JSON-RPC 2.0 over Streamable HTTP（无状态、JSON 应答），
// 以及场景、LLM、调用日志、虚拟密钥、工作空间的管理工具。工具直接复用 usecase，不复制业务规则。
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"sort"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

// 支持的协议版本，首项为最新。
var supportedVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// JSON-RPC 错误码。
const (
	CodeParse          = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternal       = -32603
)

// Tool 一个 MCP 工具。Handler 返回的值序列化为 JSON 文本内容；返回 *apperr.Error（<500）将作为 isError 工具结果。
// Handler 的 ctx 已写入令牌所属工作空间与操作人；工作空间类工具应忽略 ctx 中的工作空间，按参数自行判定权限。
type Tool struct {
	Name        string
	Description string
	InputSchema map[string]any
	Handler     func(ctx context.Context, p *admin.McpPrincipal, args json.RawMessage) (any, error)
}

// Server MCP 服务端：每个请求独立，无会话。
type Server struct {
	tools map[string]Tool
	order []string
}

func NewServer(tools []Tool) *Server {
	s := &Server{tools: make(map[string]Tool, len(tools))}
	for _, t := range tools {
		if _, dup := s.tools[t.Name]; dup {
			panic("mcp: 工具名重复: " + t.Name)
		}
		s.tools[t.Name] = t
		s.order = append(s.order, t.Name)
	}
	sort.Strings(s.order)
	return s
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func errResp(id json.RawMessage, code int, msg string) *Response {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return &Response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}}
}

// Handle 处理一条 JSON-RPC 请求体。返回 nil 表示通知（HTTP 202，无响应体）。
func (s *Server) Handle(ctx context.Context, p *admin.McpPrincipal, body []byte) *Response {
	body = bytes.TrimSpace(body)
	if len(body) > 0 && body[0] == '[' {
		return errResp(nil, CodeInvalidRequest, "不支持批量请求")
	}
	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		return errResp(nil, CodeParse, "非法 JSON")
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return errResp(req.ID, CodeInvalidRequest, "非法请求")
	}
	if len(req.ID) == 0 { // 通知：不应答
		return nil
	}
	switch req.Method {
	case "initialize":
		return s.initialize(req)
	case "ping":
		return &Response{JSONRPC: "2.0", ID: req.ID, Result: struct{}{}}
	case "tools/list":
		return s.list(req)
	case "tools/call":
		return s.call(ctx, p, req)
	}
	return errResp(req.ID, CodeMethodNotFound, "未知方法: "+req.Method)
}

func (s *Server) initialize(req request) *Response {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(req.Params, &params)
	ver := supportedVersions[0]
	for _, v := range supportedVersions {
		if v == params.ProtocolVersion {
			ver = v
		}
	}
	return &Response{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{
		"protocolVersion": ver,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": "aione-llm-hub", "version": "1.0.0"},
		"instructions":    "LLM Hub 管理端点：场景、LLM（供应商/模型）、调用日志、虚拟密钥、工作空间。权限等同令牌所属用户。",
	}}
}

func (s *Server) list(req request) *Response {
	out := make([]map[string]any, 0, len(s.order))
	for _, n := range s.order {
		t := s.tools[n]
		out = append(out, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.InputSchema})
	}
	return &Response{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": out}}
}

type toolResult struct {
	Content []map[string]string `json:"content"`
	IsError bool                `json:"isError"`
}

func textResult(text string, isErr bool) toolResult {
	return toolResult{Content: []map[string]string{{"type": "text", "text": text}}, IsError: isErr}
}

func (s *Server) call(ctx context.Context, p *admin.McpPrincipal, req request) *Response {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil || params.Name == "" {
		return errResp(req.ID, CodeInvalidParams, "缺少工具名")
	}
	t, ok := s.tools[params.Name]
	if !ok {
		return errResp(req.ID, CodeInvalidParams, "未知工具: "+params.Name)
	}
	if len(params.Arguments) == 0 || string(params.Arguments) == "null" {
		params.Arguments = json.RawMessage("{}")
	}
	result, err := t.Handler(ctx, p, params.Arguments)
	status := "ok"
	defer func() {
		slog.Info("mcp tool call", "tool", t.Name, "tokenId", p.Token.ID, "workspaceId", p.Token.WorkspaceID, "status", status)
	}()
	if err != nil {
		ae := apperr.As(err)
		if ae.Status >= 500 {
			status = "internal_error"
			slog.Error("mcp tool failed", "tool", t.Name, "err", ae)
			return errResp(req.ID, CodeInternal, "internal error")
		}
		status = "error"
		return &Response{JSONRPC: "2.0", ID: req.ID, Result: textResult(ae.Message, true)}
	}
	b, err := json.Marshal(result)
	if err != nil {
		status = "internal_error"
		return errResp(req.ID, CodeInternal, "internal error")
	}
	return &Response{JSONRPC: "2.0", ID: req.ID, Result: textResult(string(b), false)}
}
