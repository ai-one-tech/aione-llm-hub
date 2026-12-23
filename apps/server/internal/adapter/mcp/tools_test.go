package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/admin"
)

// wsOverrideDeps 构造一个最小 Deps：alpha（id 1）与 beta（id 2）两个空间，令牌绑定 alpha；
// 场景 101 建在 beta 下，用于验证 workspaceId 参数能否切换到 beta 并取到其中的场景。
func wsOverrideDeps(t *testing.T) (Deps, *admin.McpPrincipal) {
	t.Helper()
	s := &wsStore{
		spaces: map[int64]*domain.Workspace{
			1: {ID: 1, Code: "alpha", Name: "Alpha"},
			2: {ID: 2, Code: "beta", Name: "Beta"},
		},
		roles: map[int64]map[int64]string{
			1: {7: domain.RoleMember},
			2: {7: domain.RoleMember},
		},
		invs: map[int64]*domain.Invitation{},
	}
	wsRepo := wsWorkspaceRepo{s}
	team := admin.NewTeamUsecase(wsInvRepo{s: s}, wsUserRepo{}, wsRepo, nil)

	scr := newScRepo()
	scr.scenes[101] = &domain.Scene{ID: 101, Code: "beta-only", Name: "Beta Only"}

	d := Deps{
		Scene:     admin.NewSceneUsecase(scr, scInv{}),
		Workspace: admin.NewWorkspaceUsecase(wsRepo),
		Team:      team,
	}
	p := &admin.McpPrincipal{Token: domain.McpToken{ID: 1, WorkspaceID: 1}, User: domain.AdminUser{ID: 7}}
	return d, p
}

func TestWithWorkspaceArgSwitchesContext(t *testing.T) {
	d, p := wsOverrideDeps(t)
	var seen int64 = -1
	base := Tool{
		Name:        "probe",
		Description: "探测当前工作空间",
		InputSchema: obj(map[string]any{}),
		Handler: func(ctx context.Context, _ *admin.McpPrincipal, _ json.RawMessage) (any, error) {
			seen, _ = reqctx.WorkspaceID(ctx)
			return nil, nil
		},
	}
	tool := withWorkspaceArg(d, base)

	if props, _ := tool.InputSchema["properties"].(map[string]any); props["workspaceId"] == nil {
		t.Fatal("包装后的 schema 应包含 workspaceId")
	}

	if _, err := tool.Handler(reqctx.WithWorkspace(context.Background(), 1), p, json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if seen != 1 {
		t.Fatalf("未传 workspaceId 应保持令牌绑定空间: %d", seen)
	}

	if _, err := tool.Handler(reqctx.WithWorkspace(context.Background(), 1), p, json.RawMessage(`{"workspaceId":2}`)); err != nil {
		t.Fatal(err)
	}
	if seen != 2 {
		t.Fatalf("传入 workspaceId 应切换到目标空间: %d", seen)
	}
}

func TestWithWorkspaceArgRejectsNoAccess(t *testing.T) {
	d, p := wsOverrideDeps(t)
	// 把成员资格去掉，只保留 alpha 的访问权
	d.Team = admin.NewTeamUsecase(wsInvRepo{s: &wsStore{
		spaces: map[int64]*domain.Workspace{1: {ID: 1, Code: "alpha"}, 2: {ID: 2, Code: "beta"}},
		roles:  map[int64]map[int64]string{1: {7: domain.RoleMember}},
		invs:   map[int64]*domain.Invitation{},
	}}, wsUserRepo{}, wsWorkspaceRepo{&wsStore{spaces: map[int64]*domain.Workspace{1: {ID: 1}, 2: {ID: 2}}}}, nil)

	tool := withWorkspaceArg(d, Tool{
		Name:        "probe",
		InputSchema: obj(map[string]any{}),
		Handler: func(context.Context, *admin.McpPrincipal, json.RawMessage) (any, error) {
			return "ok", nil
		},
	})
	if _, err := tool.Handler(context.Background(), p, json.RawMessage(`{"workspaceId":2}`)); err == nil {
		t.Fatal("无权访问的空间应拒绝")
	}
}

// TestBuildToolsWrapsIsolatedGroupsOnly 确认 workspaceId 只加到按空间隔离的工具组，
// 工作空间管理类工具保持不变。
func TestBuildToolsWrapsIsolatedGroupsOnly(t *testing.T) {
	d, _ := wsOverrideDeps(t)
	d.Provider, d.ApiKey, d.CallLog, d.Membership = nil, nil, nil, nil // 本测试只关心 schema，不调用这些工具
	tools := map[string]Tool{}
	for _, tl := range BuildTools(d) {
		tools[tl.Name] = tl
	}
	hasWorkspaceID := func(name string) bool {
		props, _ := tools[name].InputSchema["properties"].(map[string]any)
		return props["workspaceId"] != nil
	}
	for _, n := range []string{"scene_list", "scene_get", "provider_list", "model_list"} {
		if !hasWorkspaceID(n) {
			t.Fatalf("%s 应支持 workspaceId", n)
		}
	}
	// workspace_get 本身的 workspaceId 就是必填主参数；只要它仍是 required，就说明没有被二次包装成可选项。
	req, _ := tools["workspace_get"].InputSchema["required"].([]string)
	if len(req) != 1 || req[0] != "workspaceId" {
		t.Fatalf("workspace_get 的 workspaceId 应仍为必填（未被二次包装）: %v", tools["workspace_get"].InputSchema)
	}
}

// 审计日志只提供给超级管理员的页面与接口，不开放 MCP 工具。
func TestBuildTools_NoAuditTool(t *testing.T) {
	for _, tool := range BuildTools(Deps{}) {
		if strings.Contains(strings.ToLower(tool.Name), "audit") {
			t.Fatalf("不应存在审计相关 MCP 工具: %s", tool.Name)
		}
	}
}
