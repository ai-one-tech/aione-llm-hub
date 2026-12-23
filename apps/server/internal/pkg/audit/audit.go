// Package audit 审计日志的纯逻辑部分：条目、动作码、脱敏。
// 绑定数据库的写入在 repository 包（recordAudit），避免 usecase 依赖 sqlc。
package audit

import (
	"reflect"
	"sort"
	"strings"
)

// Entry 一条待写入的审计记录；操作人、来源、IP 由写入方从 context 补全。
type Entry struct {
	Action      string
	TargetType  string
	TargetID    string
	TargetName  string
	Summary     string
	WorkspaceID int64 // 0 表示无
	Failed      bool
	Detail      map[string]any
}

// 动作码。
const (
	ActionLoginSuccess   = "auth.login_success"
	ActionLoginFailed    = "auth.login_failed"
	ActionLogout         = "auth.logout"
	ActionChangePassword = "auth.change_password"
	ActionRegister       = "auth.register"

	ActionUserCreate        = "user.create"
	ActionUserUpdate        = "user.update"
	ActionUserResetPassword = "user.reset_password"
	ActionUserSetStatus     = "user.set_status"
	ActionUserDelete        = "user.delete"
	ActionUserSetWorkspaces = "user.set_workspaces"

	ActionWorkspaceCreate = "workspace.create"
	ActionWorkspaceUpdate = "workspace.update"
	ActionWorkspaceDelete = "workspace.delete"

	ActionMemberSetRole          = "member.set_role"
	ActionMemberRemove           = "member.remove"
	ActionMemberAdd              = "member.add"
	ActionMemberSetWorkspaceUser = "member.set_workspace_members"

	ActionInvitationCreate = "invitation.create"
	ActionInvitationResend = "invitation.resend"
	ActionInvitationRevoke = "invitation.revoke"
	ActionInvitationAccept = "invitation.accept"

	ActionSceneCreate = "scene.create"
	ActionSceneUpdate = "scene.update"
	ActionSceneDelete = "scene.delete"
	ActionSceneImport = "scene.import"

	ActionSceneVersionCreate    = "scene_version.create"
	ActionSceneVersionUpdate    = "scene_version.update"
	ActionSceneVersionActivate  = "scene_version.activate"
	ActionSceneVersionArchive   = "scene_version.archive"
	ActionSceneVersionSetStatus = "scene_version.set_status"

	ActionProviderCreate           = "provider.create"
	ActionProviderUpdate           = "provider.update"
	ActionProviderDelete           = "provider.delete"
	ActionProviderSetStatus        = "provider.set_status"
	ActionProviderTransfer         = "provider.transfer"
	ActionProviderSyncModels       = "provider.sync_models"
	ActionProviderRevealCredential = "provider.reveal_credential"

	ActionModelCreate    = "model.create"
	ActionModelUpdate    = "model.update"
	ActionModelDelete    = "model.delete"
	ActionModelSetStatus = "model.set_status"

	ActionApiKeyCreate    = "api_key.create"
	ActionApiKeyUpdate    = "api_key.update"
	ActionApiKeyDelete    = "api_key.delete"
	ActionApiKeySetStatus = "api_key.set_status"

	ActionMcpTokenCreate    = "mcp_token.create"
	ActionMcpTokenDelete    = "mcp_token.delete"
	ActionMcpTokenSetStatus = "mcp_token.set_status"

	ActionEvalDatasetCreate    = "eval_dataset.create"
	ActionEvalDatasetUpdate    = "eval_dataset.update"
	ActionEvalDatasetDelete    = "eval_dataset.delete"
	ActionEvalDatasetImport    = "eval_dataset.import"
	ActionEvalItemCreate       = "eval_dataset_item.create"
	ActionEvalItemUpdate       = "eval_dataset_item.update"
	ActionEvalItemDelete       = "eval_dataset_item.delete"
	ActionEvalTaskCreate       = "eval_task.create"
	ActionEvalTaskStart        = "eval_task.start"
	ActionEvalTaskCancel       = "eval_task.cancel"
	ActionEvalTaskDelete       = "eval_task.delete"
	ActionEvalCandidatePublish = "eval_candidate.publish"
	ActionEvalResultSetScore   = "eval_result.set_score"
	ActionPlaygroundCreate     = "playground_session.create"
	ActionPlaygroundDelete     = "playground_session.delete"
	ActionSettingUpdate        = "setting.update"
	ActionSQLConsoleExec       = "sql_console.exec"
	ActionAuditPurge           = "audit.purge"
)

// 来源。
const (
	SourceHTTP       = "http"
	SourceMCP        = "mcp"
	SourceSQLConsole = "sql_console"
	SourceSystem     = "system"
)

const mask = "***"

var sensitiveKeys = []string{"password", "token", "secret", "key", "hash", "credential"}

func isSensitive(k string) bool {
	lk := strings.ToLower(k)
	for _, s := range sensitiveKeys {
		if strings.Contains(lk, s) {
			return true
		}
	}
	return false
}

// Redact 递归脱敏：键名含 password/token/secret/key/hash/credential 的值替换为 "***"。返回新 map，不修改入参。
func Redact(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		switch {
		case isSensitive(k):
			out[k] = mask
		default:
			out[k] = redactValue(v)
		}
	}
	return out
}

func redactValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return Redact(t)
	case []any:
		s := make([]any, len(t))
		for i := range t {
			s[i] = redactValue(t[i])
		}
		return s
	default:
		return v
	}
}

// ChangedFields 返回 after 中与 before 不同（含新增）的键，按字典序。
func ChangedFields(before, after map[string]any) []string {
	var out []string
	for k, av := range after {
		bv, ok := before[k]
		if !ok || !equal(bv, av) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func equal(a, b any) bool { return reflect.DeepEqual(a, b) }
