package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"

	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/usecase/admin"
)

// Deps 工具依赖的用例。
type Deps struct {
	Scene      *admin.SceneUsecase
	Provider   *admin.ProviderUsecase
	ApiKey     *admin.ApiKeyUsecase
	CallLog    *admin.CallLogUsecase
	Workspace  *admin.WorkspaceUsecase
	Membership *admin.MembershipUsecase
	Team       *admin.TeamUsecase
}

// BuildTools 汇总全部工具。场景、调用日志、虚拟密钥按工作空间隔离，统一支持可选的 workspaceId 参数；
// 供应商/模型为平台级、工作空间类工具自带 workspaceId 语义，均不包装。
func BuildTools(d Deps) []Tool {
	var all []Tool
	for _, g := range [][]Tool{sceneTools(d), callLogTools(d), apiKeyTools(d)} {
		for _, t := range g {
			all = append(all, withWorkspaceArg(d, t))
		}
	}
	all = append(all, llmTools(d)...)
	all = append(all, workspaceTools(d)...)
	return all
}

const workspaceArgDesc = "目标工作空间 ID，可选。不传则作用于令牌绑定的空间（workspace_list 中 current=true 的那个）；" +
	"传入则作用于该空间，需令牌用户是其成员（超级管理员不限），否则按「不存在」处理。"

// withWorkspaceArg 为按工作空间隔离的工具增加可选 workspaceId：校验令牌用户对该空间的访问权后，
// 把 ctx 中的工作空间切换到目标空间；权限规则与管理端 X-Workspace-Id 一致。
func withWorkspaceArg(d Deps, t Tool) Tool {
	props := make(map[string]any)
	if old, ok := t.InputSchema["properties"].(map[string]any); ok {
		for k, v := range old {
			props[k] = v
		}
	}
	props["workspaceId"] = intProp(workspaceArgDesc)
	sc := make(schema, len(t.InputSchema)+1)
	for k, v := range t.InputSchema {
		sc[k] = v
	}
	sc["properties"] = props
	inner := t.Handler
	t.InputSchema = sc
	t.Handler = func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
		var a struct {
			WorkspaceID *int64 `json:"workspaceId"`
		}
		if len(bytes.TrimSpace(raw)) > 0 {
			if err := args(raw, &a); err != nil {
				return nil, err
			}
		}
		if a.WorkspaceID != nil && *a.WorkspaceID != p.Token.WorkspaceID {
			id := *a.WorkspaceID
			if _, err := authorizeWorkspace(ctx, d, p, id, false); err != nil {
				return nil, err
			}
			slog.Info("mcp workspace override", "tool", t.Name, "tokenId", p.Token.ID, "boundWorkspaceId", p.Token.WorkspaceID, "targetWorkspaceId", id)
			ctx = reqctx.WithWorkspace(ctx, id)
		}
		return inner(ctx, p, raw)
	}
	return t
}
