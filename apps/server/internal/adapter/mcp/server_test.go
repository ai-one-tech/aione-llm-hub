package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

func coreServer() *Server {
	return NewServer([]Tool{
		{Name: "echo", Description: "回显", InputSchema: obj(map[string]any{"msg": strProp("内容")}, "msg"),
			Handler: func(_ context.Context, _ *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					Msg string `json:"msg"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				return map[string]string{"msg": a.Msg}, nil
			}},
		{Name: "missing", Description: "不存在", InputSchema: obj(nil),
			Handler: func(context.Context, *admin.McpPrincipal, json.RawMessage) (any, error) {
				return nil, apperr.NotFound("场景不存在")
			}},
		{Name: "boom", Description: "内部错误", InputSchema: obj(nil),
			Handler: func(context.Context, *admin.McpPrincipal, json.RawMessage) (any, error) {
				return nil, apperr.Internal(errors.New("db password=secret leaked"))
			}},
	})
}

func rpc(t *testing.T, s *Server, body string) map[string]any {
	t.Helper()
	resp := s.Handle(context.Background(), &admin.McpPrincipal{}, []byte(body))
	if resp == nil {
		return nil
	}
	b, _ := json.Marshal(resp)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

func errCode(m map[string]any) float64 {
	e, _ := m["error"].(map[string]any)
	c, _ := e["code"].(float64)
	return c
}

func TestInitializeNegotiatesVersion(t *testing.T) {
	s := coreServer()
	m := rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`)
	r := m["result"].(map[string]any)
	if r["protocolVersion"] != "2024-11-05" {
		t.Fatalf("应回显客户端支持的版本: %v", r["protocolVersion"])
	}
	if _, ok := r["capabilities"].(map[string]any)["tools"]; !ok {
		t.Fatal("缺少 tools 能力")
	}
	m = rpc(t, s, `{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if m["result"].(map[string]any)["protocolVersion"] != supportedVersions[0] {
		t.Fatal("不支持的版本应回落到最新")
	}
}

func TestPingAndList(t *testing.T) {
	s := coreServer()
	if m := rpc(t, s, `{"jsonrpc":"2.0","id":"a","method":"ping"}`); m["id"] != "a" || m["error"] != nil {
		t.Fatalf("ping: %v", m)
	}
	m := rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	tools := m["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 3 || tools[0].(map[string]any)["name"] != "boom" { // 按名称排序
		t.Fatalf("tools: %v", tools)
	}
	if tools[1].(map[string]any)["inputSchema"] == nil {
		t.Fatal("缺少 inputSchema")
	}
}

func TestProtocolErrors(t *testing.T) {
	s := coreServer()
	if c := errCode(rpc(t, s, `{not json`)); c != CodeParse {
		t.Fatalf("非法 JSON: %v", c)
	}
	if c := errCode(rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"nope"}`)); c != CodeMethodNotFound {
		t.Fatalf("未知方法: %v", c)
	}
	if c := errCode(rpc(t, s, `{"jsonrpc":"1.0","id":1,"method":"ping"}`)); c != CodeInvalidRequest {
		t.Fatalf("版本非法: %v", c)
	}
	if c := errCode(rpc(t, s, `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`)); c != CodeInvalidRequest {
		t.Fatalf("批量: %v", c)
	}
	if c := errCode(rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ghost"}}`)); c != CodeInvalidParams {
		t.Fatalf("未知工具: %v", c)
	}
	if c := errCode(rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{}}`)); c != CodeInvalidParams {
		t.Fatalf("缺工具名: %v", c)
	}
}

func TestNotificationHasNoResponse(t *testing.T) {
	if rpc(t, coreServer(), `{"jsonrpc":"2.0","method":"notifications/initialized"}`) != nil {
		t.Fatal("通知不应有应答")
	}
}

func toolText(m map[string]any) (string, bool) {
	r := m["result"].(map[string]any)
	c := r["content"].([]any)[0].(map[string]any)
	return c["text"].(string), r["isError"].(bool)
}

func TestToolCallMapping(t *testing.T) {
	s := coreServer()
	text, isErr := toolText(rpc(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"msg":"hi"}}}`))
	if isErr || text != `{"msg":"hi"}` {
		t.Fatalf("成功: %q %v", text, isErr)
	}
	// 业务错误 → isError 工具结果，保留原文案
	text, isErr = toolText(rpc(t, s, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"missing"}}`))
	if !isErr || text != "场景不存在" {
		t.Fatalf("业务错误: %q %v", text, isErr)
	}
	// 参数类型错误 → 400 → isError
	_, isErr = toolText(rpc(t, s, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"msg":5}}}`))
	if !isErr {
		t.Fatal("参数类型错误应为 isError")
	}
	// 缺省 arguments 视为 {}
	if _, isErr = toolText(rpc(t, s, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"missing"}}`)); !isErr {
		t.Fatal("缺省 arguments")
	}
	// 内部错误 → JSON-RPC -32603，且不泄露底层原因
	m := rpc(t, s, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"boom"}}`)
	if errCode(m) != CodeInternal {
		t.Fatalf("内部错误: %v", m)
	}
	b, _ := json.Marshal(m)
	if strings.Contains(string(b), "secret") {
		t.Fatalf("泄露底层原因: %s", b)
	}
}

func TestViewLowerCamelKeys(t *testing.T) {
	type in struct {
		ID          int64
		WorkspaceID int64
		BaseURL     string
		TimeoutMS   int32
		Name        string
		Nested      []struct{ ModelID int64 }
	}
	v := in{ID: 1, WorkspaceID: 2, BaseURL: "u", TimeoutMS: 3, Name: "n", Nested: []struct{ ModelID int64 }{{ModelID: 4}}}
	b, _ := json.Marshal(view(v))
	want := `{"baseUrl":"u","id":1,"name":"n","nested":[{"modelId":4}],"timeoutMs":3,"workspaceId":2}`
	if string(b) != want {
		t.Fatalf("got %s\nwant %s", b, want)
	}
}
