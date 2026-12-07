package mcp

import "aione-llm-hub/server/internal/usecase/admin"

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

// BuildTools 汇总全部工具。
func BuildTools(d Deps) []Tool {
	var all []Tool
	for _, g := range [][]Tool{sceneTools(d), llmTools(d), callLogTools(d), apiKeyTools(d), workspaceTools(d)} {
		all = append(all, g...)
	}
	return all
}
