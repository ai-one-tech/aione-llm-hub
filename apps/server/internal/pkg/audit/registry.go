package audit

// Policy 一条写库 sqlc 查询的审计策略。
type Policy struct {
	Audited bool
	Action  string // 审计项：对应的动作码（多个用 | 分隔）
	Reason  string // 豁免项：必须写明理由
}

func a(action string) Policy { return Policy{Audited: true, Action: action} }
func x(reason string) Policy { return Policy{Reason: reason} }

const (
	reasonLog        = "审计自身，不记录对自身的写入"
	reasonHeartbeat  = "高频心跳/统计更新，无审计价值"
	reasonEmailCode  = "验证码流水；发送与校验结果由登录、注册事件覆盖"
	reasonScheduler  = "评测调度器内部状态流转，非人工操作；人工的创建/启动/取消/删除已审计"
	reasonPlayground = "调试台对话内容，高频且属个人内容；会话的创建与删除已审计"
)

// Registry 登记每一条写库 sqlc 查询（键为 sqlc 生成的方法名）：审计，或豁免并写理由。
// 新增写库查询未登记时，仓储包的守卫测试会失败。
// 日志表（call_log、usage_daily_stat）的写入为手写 SQL，不经 sqlc，由守卫测试单独约束。
var Registry = map[string]Policy{
	// 审计自身
	"InsertAuditLog": x(reasonLog),
	"PurgeAuditLogs": x("保留期限清理；由 audit.purge 事件汇总记录"),

	// 用户
	"CreateAdminUser":          a(ActionUserCreate),
	"CreateAdminUserWithEmail": a(ActionRegister),
	"UpdateAdminUser":          a(ActionUserUpdate),
	"SetAdminUserPassword":     a(ActionUserResetPassword + "|" + ActionChangePassword),
	"SetAdminUserStatus":       a(ActionUserSetStatus),
	"DeleteAdminUser":          a(ActionUserDelete),
	"TouchAdminUserLogin":      x("最近登录时间；由 auth.login_success 覆盖"),

	// 工作空间、成员、邀请
	"CreateWorkspace":               a(ActionWorkspaceCreate),
	"UpdateWorkspace":               a(ActionWorkspaceUpdate),
	"DeleteWorkspace":               a(ActionWorkspaceDelete),
	"AddWorkspaceMembers":           a(ActionMemberSetWorkspaceUser),
	"DeleteMembersByWorkspaceNotIn": a(ActionMemberSetWorkspaceUser),
	"AddUserWorkspaces":             a(ActionUserSetWorkspaces),
	"DeleteMembersByUserNotIn":      a(ActionUserSetWorkspaces),
	"SetWorkspaceMemberRole":        a(ActionMemberSetRole),
	"RemoveWorkspaceMember":         a(ActionMemberRemove),
	"AddWorkspaceMemberWithRole":    a(ActionInvitationAccept),
	"CreateInvitation":              a(ActionInvitationCreate),
	"RefreshInvitation":             a(ActionInvitationResend),
	"RevokeInvitation":              a(ActionInvitationRevoke),
	"AcceptInvitation":              a(ActionInvitationAccept),
	"MarkInvitationSent":            x("邮件发送状态回写，系统行为"),
	"SetAdminUserEmailIfEmpty":      x("随 invitation.accept 在同一事务内由 accept() 记录"),
	"CreateEmailCode":               x(reasonEmailCode),
	"AddEmailCodeAttempt":           x(reasonEmailCode),
	"ConsumeEmailCode":              x(reasonEmailCode),
	"DeleteExpiredEmailCodes":       x(reasonEmailCode),

	// 供应商 / 模型 / 虚拟密钥 / MCP 令牌
	"CreateProvider":         a(ActionProviderCreate),
	"UpdateProvider":         a(ActionProviderUpdate),
	"SetProviderStatus":      a(ActionProviderSetStatus),
	"DeleteProvider":         a(ActionProviderDelete),
	"DeleteModelsOfProvider": a(ActionProviderDelete),
	"CreateModel":            a(ActionModelCreate),
	"UpdateModel":            a(ActionModelUpdate),
	"SetModelStatus":         a(ActionModelSetStatus),
	"SetModelsStatus":        a(ActionModelSetStatus),
	"DeleteModel":            a(ActionModelDelete),
	"CreateApiKey":           a(ActionApiKeyCreate),
	"UpdateApiKey":           a(ActionApiKeyUpdate),
	"SetApiKeyStatus":        a(ActionApiKeySetStatus),
	"DeleteApiKey":           a(ActionApiKeyDelete),
	"TouchApiKeys":           x(reasonHeartbeat),
	"CreateMcpToken":         a(ActionMcpTokenCreate),
	"SetMcpTokenStatus":      a(ActionMcpTokenSetStatus),
	"DeleteMcpToken":         a(ActionMcpTokenDelete),
	"TouchMcpToken":          x(reasonHeartbeat),

	// 场景
	"CreateScene":           a(ActionSceneCreate),
	"UpdateScene":           a(ActionSceneUpdate),
	"DeleteScene":           a(ActionSceneDelete),
	"CreateSceneVersion":    a(ActionSceneVersionCreate),
	"UpdateSceneVersion":    a(ActionSceneVersionUpdate),
	"SetSceneVersionStatus": a(ActionSceneVersionArchive),
	"ActivateSceneVersion":  a(ActionSceneVersionActivate),
	"InsertSceneActivation": a(ActionSceneVersionActivate),

	// 评测
	"CreateEvalDataset":         a(ActionEvalDatasetCreate),
	"UpdateEvalDataset":         a(ActionEvalDatasetUpdate),
	"DeleteEvalDataset":         a(ActionEvalDatasetDelete),
	"InsertEvalItem":            a(ActionEvalItemCreate),
	"UpdateEvalItem":            a(ActionEvalItemUpdate),
	"DeleteEvalItem":            a(ActionEvalItemDelete),
	"CreateEvalTask":            a(ActionEvalTaskCreate),
	"CreateEvalCandidate":       a(ActionEvalTaskCreate),
	"StartEvalTask":             a(ActionEvalTaskStart),
	"CancelEvalTask":            a(ActionEvalTaskCancel),
	"SoftDeleteEvalTask":        a(ActionEvalTaskDelete),
	"SoftDeleteEvalCandidates":  a(ActionEvalTaskDelete),
	"DeleteEvalResultsByTask":   a(ActionEvalTaskDelete),
	"SetEvalCandidatePublished": a(ActionEvalCandidatePublish),
	"SetEvalManualScore":        a(ActionEvalResultSetScore),
	"InsertEvalResult":          x("评测运行产生的结果，批量写入；任务级操作已审计"),
	"ClaimEvalTasks":            x(reasonScheduler),
	"HeartbeatEvalTask":         x(reasonScheduler),
	"SyncEvalProgress":          x(reasonScheduler),
	"FinishEvalTask":            x(reasonScheduler),

	// 调试台
	"CreatePlaygroundSession": a(ActionPlaygroundCreate),
	"DeletePlaygroundSession": a(ActionPlaygroundDelete),
	"RenamePlaygroundSession": x(reasonPlayground),
	"TouchPlaygroundSession":  x(reasonPlayground),
	"AddPlaygroundMessage":    x(reasonPlayground),
}
