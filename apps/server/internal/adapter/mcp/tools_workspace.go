package mcp

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/usecase/admin"
)

// authorizeWorkspace 以令牌用户在目标空间的实时角色判定权限（规则与管理端一致，不使用令牌绑定的空间）。
// 无访问权一律「不存在」（不泄露存在性）；needManage 时有访问权但非 super/admin 返回 Forbidden。
// 返回用户在该空间的角色（super / admin / member）。
func authorizeWorkspace(ctx context.Context, d Deps, p *admin.McpPrincipal, workspaceID int64, needManage bool) (string, error) {
	if workspaceID <= 0 {
		return "", apperr.BadRequest("workspaceId 必填且需为正整数")
	}
	role, err := d.Team.RoleOf(ctx, p.User.ID, p.User.IsSuper, workspaceID)
	if err != nil {
		return "", err
	}
	if role == "" {
		return "", apperr.NotFound("工作空间不存在")
	}
	if needManage && !admin.CanManageRole(role) {
		return "", apperr.Forbidden("仅超级管理员或工作空间管理员可操作")
	}
	return role, nil
}

// ---- 输出结构（专用，不含敏感字段） ----

type wsOut struct {
	ID        int64     `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Role      string    `json:"role,omitempty"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toWsOut(w *domain.Workspace, role string) wsOut {
	return wsOut{ID: w.ID, Code: w.Code, Name: w.Name, Role: role, CreatedBy: w.CreatedBy, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}
}

type wsMemberOut struct {
	UserID      int64      `json:"userId"`
	Username    string     `json:"username"`
	DisplayName string     `json:"displayName"`
	Email       string     `json:"email"`
	Role        string     `json:"role"`
	Status      string     `json:"status"`
	JoinedAt    time.Time  `json:"joinedAt"`
	LastLoginAt *time.Time `json:"lastLoginAt,omitempty"`
}

// wsInvitationOut 邀请输出：不含邀请链接与令牌。
type wsInvitationOut struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Status    string    `json:"status"`
	InvitedBy string    `json:"invitedBy"`
	ExpiresAt time.Time `json:"expiresAt"`
	EmailSent *bool     `json:"emailSent,omitempty"` // 仅发送/重发时返回
}

func toWsInvitationOut(i *domain.Invitation, now time.Time) wsInvitationOut {
	return wsInvitationOut{ID: i.ID, Email: i.Email, Role: i.Role, Status: i.Effective(now), InvitedBy: i.InvitedBy, ExpiresAt: i.ExpiresAt}
}

func toWsInviteResult(r *admin.InviteResult) wsInvitationOut {
	out := toWsInvitationOut(r.Invitation, time.Now())
	sent := r.EmailSent
	out.EmailSent = &sent // 丢弃 InviteURL
	return out
}

// auditWs 写操作审计日志。
func auditWs(tool string, p *admin.McpPrincipal, workspaceID int64, err error) {
	status := "ok"
	if err != nil {
		status = "error"
	}
	slog.Info("mcp workspace write", "tool", tool, "tokenId", p.Token.ID, "targetWorkspaceId", workspaceID, "result", status)
}

type wsIDArgs struct {
	WorkspaceID int64 `json:"workspaceId"`
}

func wsIDProp() schema { return intProp("目标工作空间 ID") }

func workspaceTools(d Deps) []Tool {
	return []Tool{
		{
			Name:        "workspace_list",
			Description: "列出当前令牌用户可见的工作空间（超级管理员为全部，其余为已加入的），并附带该用户在各空间的角色（super/admin/member）。",
			InputSchema: obj(map[string]any{}),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				items, err := d.Membership.ListWorkspaces(ctx, p.User.ID, p.User.IsSuper)
				if err != nil {
					return nil, err
				}
				var roles map[int64]string
				if !p.User.IsSuper {
					if roles, err = d.Team.RolesByUser(ctx, p.User.ID); err != nil {
						return nil, err
					}
				}
				out := make([]wsOut, 0, len(items))
				for i := range items {
					role := roles[items[i].ID]
					if p.User.IsSuper {
						role = domain.RoleSuper
					}
					out = append(out, toWsOut(&items[i], role))
				}
				return out, nil
			},
		},
		{
			Name:        "workspace_get",
			Description: "获取指定工作空间详情（需可访问该空间；无权访问的空间表现为不存在）。",
			InputSchema: obj(map[string]any{"workspaceId": wsIDProp()}, "workspaceId"),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a wsIDArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				role, err := authorizeWorkspace(ctx, d, p, a.WorkspaceID, false)
				if err != nil {
					return nil, err
				}
				w, err := d.Workspace.Get(ctx, a.WorkspaceID)
				if err != nil {
					return nil, err
				}
				return toWsOut(w, role), nil
			},
		},
		{
			Name:        "workspace_create",
			Description: "创建工作空间（仅超级管理员）。code 为 2~63 位小写字母、数字、下划线或连字符，且以字母或数字开头，创建后不可修改；code 已存在会报错。",
			InputSchema: obj(map[string]any{
				"code": strProp("工作空间编码，全局唯一"),
				"name": strProp("工作空间名称"),
			}, "code", "name"),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct{ Code, Name string }
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if !p.User.IsSuper {
					return nil, apperr.Forbidden("仅超级管理员可操作")
				}
				w, err := d.Workspace.Create(ctx, a.Code, a.Name)
				if w != nil {
					auditWs("workspace_create", p, w.ID, err)
				} else {
					auditWs("workspace_create", p, 0, err)
				}
				if err != nil {
					return nil, err
				}
				return toWsOut(w, domain.RoleSuper), nil
			},
		},
		{
			Name:        "workspace_update",
			Description: "修改工作空间名称（code 不可改）。需超级管理员或该空间管理员。",
			InputSchema: obj(map[string]any{"workspaceId": wsIDProp(), "name": strProp("新的工作空间名称")}, "workspaceId", "name"),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					wsIDArgs
					Name string `json:"name"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				role, err := authorizeWorkspace(ctx, d, p, a.WorkspaceID, true)
				if err != nil {
					return nil, err
				}
				w, err := d.Workspace.Update(ctx, a.WorkspaceID, a.Name)
				auditWs("workspace_update", p, a.WorkspaceID, err)
				if err != nil {
					return nil, err
				}
				return toWsOut(w, role), nil
			},
		},
		{
			Name:        "workspace_delete",
			Description: "删除工作空间（软删除：空间数据保留但不可达，令牌随之失效）。需超级管理员或该空间管理员；必须传入 confirmCode 且等于该空间的 code，否则拒绝。",
			InputSchema: obj(map[string]any{
				"workspaceId": wsIDProp(),
				"confirmCode": strProp("二次确认：必须等于该工作空间的 code"),
			}, "workspaceId", "confirmCode"),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					wsIDArgs
					ConfirmCode string `json:"confirmCode"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if _, err := authorizeWorkspace(ctx, d, p, a.WorkspaceID, true); err != nil {
					return nil, err
				}
				w, err := d.Workspace.Get(ctx, a.WorkspaceID)
				if err != nil {
					return nil, err
				}
				if a.ConfirmCode == "" || a.ConfirmCode != w.Code {
					return nil, apperr.BadRequest("confirmCode 必须等于该工作空间的 code")
				}
				err = d.Workspace.Delete(ctx, a.WorkspaceID)
				auditWs("workspace_delete", p, a.WorkspaceID, err)
				if err != nil {
					return nil, err
				}
				return map[string]any{"deleted": true, "workspaceId": a.WorkspaceID}, nil
			},
		},
		{
			Name:        "workspace_member_list",
			Description: "列出工作空间成员及其角色（需可访问该空间）。",
			InputSchema: obj(map[string]any{"workspaceId": wsIDProp()}, "workspaceId"),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a wsIDArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				role, err := authorizeWorkspace(ctx, d, p, a.WorkspaceID, false)
				if err != nil {
					return nil, err
				}
				items, err := d.Team.Members(ctx, a.WorkspaceID)
				if err != nil {
					return nil, err
				}
				out := make([]wsMemberOut, 0, len(items))
				for _, m := range items {
					out = append(out, wsMemberOut{
						UserID: m.UserID, Username: m.Username, DisplayName: m.DisplayName, Email: m.Email,
						Role: m.Role, Status: m.Status, JoinedAt: m.JoinedAt, LastLoginAt: m.LastLoginAt,
					})
				}
				return map[string]any{"canManage": admin.CanManageRole(role), "members": out}, nil
			},
		},
		{
			Name:        "workspace_member_set_role",
			Description: "调整工作空间成员角色（admin/member）。需超级管理员或该空间管理员；不能修改自己的角色。",
			InputSchema: obj(map[string]any{
				"workspaceId": wsIDProp(),
				"userId":      intProp("目标成员的用户 ID"),
				"role":        enumProp("新角色", domain.RoleAdmin, domain.RoleMember),
			}, "workspaceId", "userId", "role"),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					wsIDArgs
					UserID int64  `json:"userId"`
					Role   string `json:"role"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if _, err := authorizeWorkspace(ctx, d, p, a.WorkspaceID, true); err != nil {
					return nil, err
				}
				if a.UserID <= 0 {
					return nil, apperr.BadRequest("userId 必填且需为正整数")
				}
				err := d.Team.SetMemberRole(ctx, a.WorkspaceID, p.User.ID, a.UserID, a.Role)
				auditWs("workspace_member_set_role", p, a.WorkspaceID, err)
				if err != nil {
					return nil, err
				}
				return map[string]any{"ok": true, "userId": a.UserID, "role": a.Role}, nil
			},
		},
		{
			Name:        "workspace_member_remove",
			Description: "移除工作空间成员。需超级管理员或该空间管理员；不能移除自己。",
			InputSchema: obj(map[string]any{"workspaceId": wsIDProp(), "userId": intProp("目标成员的用户 ID")}, "workspaceId", "userId"),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					wsIDArgs
					UserID int64 `json:"userId"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if _, err := authorizeWorkspace(ctx, d, p, a.WorkspaceID, true); err != nil {
					return nil, err
				}
				if a.UserID <= 0 {
					return nil, apperr.BadRequest("userId 必填且需为正整数")
				}
				err := d.Team.RemoveMember(ctx, a.WorkspaceID, p.User.ID, a.UserID)
				auditWs("workspace_member_remove", p, a.WorkspaceID, err)
				if err != nil {
					return nil, err
				}
				return map[string]any{"ok": true, "userId": a.UserID}, nil
			},
		},
		{
			Name:        "workspace_invitation_list",
			Description: "列出工作空间待处理邀请（需超级管理员或该空间管理员）。结果不含邀请链接或令牌。",
			InputSchema: obj(map[string]any{"workspaceId": wsIDProp()}, "workspaceId"),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a wsIDArgs
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if _, err := authorizeWorkspace(ctx, d, p, a.WorkspaceID, true); err != nil {
					return nil, err
				}
				items, err := d.Team.Invitations(ctx, a.WorkspaceID)
				if err != nil {
					return nil, err
				}
				now := time.Now()
				out := make([]wsInvitationOut, 0, len(items))
				for i := range items {
					out = append(out, toWsInvitationOut(&items[i], now))
				}
				return out, nil
			},
		},
		{
			Name:        "workspace_invitation_create",
			Description: "按邮箱邀请成员加入工作空间并发送邀请邮件（需超级管理员或该空间管理员）。该邮箱已有待处理邀请时视为重发；已是成员会报错。出于安全，结果不返回邀请链接，仅返回邀请状态与邮件是否发送成功。",
			InputSchema: obj(map[string]any{
				"workspaceId": wsIDProp(),
				"email":       strProp("被邀请人邮箱"),
				"role":        enumProp("授予的角色", domain.RoleAdmin, domain.RoleMember),
				"baseUrl":     strProp("站点公开地址（如 https://hub.example.com），用于生成邀请链接；系统未配置站点地址时必填"),
			}, "workspaceId", "email", "role"),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					wsIDArgs
					Email   string `json:"email"`
					Role    string `json:"role"`
					BaseURL string `json:"baseUrl"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if _, err := authorizeWorkspace(ctx, d, p, a.WorkspaceID, true); err != nil {
					return nil, err
				}
				res, err := d.Team.Invite(ctx, a.WorkspaceID, a.Email, a.Role, a.BaseURL)
				auditWs("workspace_invitation_create", p, a.WorkspaceID, err)
				if err != nil {
					return nil, err
				}
				return toWsInviteResult(res), nil
			},
		},
		{
			Name:        "workspace_invitation_resend",
			Description: "重发邀请（刷新有效期并重新发送邮件，旧链接失效；需超级管理员或该空间管理员）。结果不返回邀请链接。",
			InputSchema: obj(map[string]any{
				"workspaceId":  wsIDProp(),
				"invitationId": intProp("邀请 ID"),
				"baseUrl":      strProp("站点公开地址，用于生成邀请链接；系统未配置站点地址时必填"),
			}, "workspaceId", "invitationId"),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					wsIDArgs
					InvitationID int64  `json:"invitationId"`
					BaseURL      string `json:"baseUrl"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if _, err := authorizeWorkspace(ctx, d, p, a.WorkspaceID, true); err != nil {
					return nil, err
				}
				if a.InvitationID <= 0 {
					return nil, apperr.BadRequest("invitationId 必填且需为正整数")
				}
				res, err := d.Team.Resend(ctx, a.WorkspaceID, a.InvitationID, a.BaseURL)
				auditWs("workspace_invitation_resend", p, a.WorkspaceID, err)
				if err != nil {
					return nil, err
				}
				return toWsInviteResult(res), nil
			},
		},
		{
			Name:        "workspace_invitation_revoke",
			Description: "撤销待处理邀请（需超级管理员或该空间管理员）。",
			InputSchema: obj(map[string]any{"workspaceId": wsIDProp(), "invitationId": intProp("邀请 ID")}, "workspaceId", "invitationId"),
			Handler: func(ctx context.Context, p *admin.McpPrincipal, raw json.RawMessage) (any, error) {
				var a struct {
					wsIDArgs
					InvitationID int64 `json:"invitationId"`
				}
				if err := args(raw, &a); err != nil {
					return nil, err
				}
				if _, err := authorizeWorkspace(ctx, d, p, a.WorkspaceID, true); err != nil {
					return nil, err
				}
				if a.InvitationID <= 0 {
					return nil, apperr.BadRequest("invitationId 必填且需为正整数")
				}
				err := d.Team.Revoke(ctx, a.WorkspaceID, a.InvitationID)
				auditWs("workspace_invitation_revoke", p, a.WorkspaceID, err)
				if err != nil {
					return nil, err
				}
				return map[string]any{"ok": true, "invitationId": a.InvitationID}, nil
			},
		},
	}
}
