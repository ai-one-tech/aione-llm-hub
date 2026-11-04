package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/pkg/secret"
	"aione-llm-hub/server/internal/usecase/port"
)

// InviteTTL 邀请链接有效期。
const InviteTTL = 7 * 24 * time.Hour

// TeamUsecase 工作空间成员与邮箱邀请管理。
// 超级管理员与空间内 admin 角色可管理；邀请凭 token 接受，既可用已有账号，也可自助注册新账号。
type TeamUsecase struct {
	repo       port.InvitationRepository
	users      port.AdminUserRepository
	workspaces port.WorkspaceRepository
	mailer     port.Mailer
	baseURL    func() string // 站点公开地址（系统设置），为空时回退请求方传入的 baseUrl
	now        func() time.Time
}

func NewTeamUsecase(repo port.InvitationRepository, users port.AdminUserRepository, workspaces port.WorkspaceRepository, mailer port.Mailer) *TeamUsecase {
	return &TeamUsecase{repo: repo, users: users, workspaces: workspaces, mailer: mailer, now: time.Now}
}

// SetBaseURL 注入站点公开地址的读取函数（运行期可调）。
func (u *TeamUsecase) SetBaseURL(f func() string) { u.baseURL = f }

// InviteResult 创建/重发邀请的结果。邮件失败不算接口失败：返回链接供管理员手动转发。
type InviteResult struct {
	Invitation *domain.Invitation
	InviteURL  string
	EmailSent  bool
	SendError  string
}

// InvitationPreview 邀请预览（公开接口，不含 token 与哈希）。
type InvitationPreview struct {
	WorkspaceName string
	Email         string
	Role          string
	InvitedBy     string
	ExpiresAt     time.Time
	UserExists    bool // 该邮箱已有账号，应登录后接受而非注册
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// RoleOf 操作人在空间内的角色：超级管理员为 super，成员为 admin / member，非成员返回空串。
func (u *TeamUsecase) RoleOf(ctx context.Context, userID int64, isSuper bool, workspaceID int64) (string, error) {
	if isSuper {
		return domain.RoleSuper, nil
	}
	role, err := u.repo.MemberRole(ctx, workspaceID, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", apperr.Internal(err)
	}
	return role, nil
}

// RolesByUser 用户在各空间的角色（用于工作空间列表标注）。
func (u *TeamUsecase) RolesByUser(ctx context.Context, userID int64) (map[int64]string, error) {
	m, err := u.repo.RolesByUser(ctx, userID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return m, nil
}

func CanManageRole(role string) bool { return role == domain.RoleSuper || role == domain.RoleAdmin }

func (u *TeamUsecase) Members(ctx context.Context, workspaceID int64) ([]domain.WorkspaceMember, error) {
	if _, err := u.workspaces.Get(ctx, workspaceID); err != nil {
		return nil, wsErr(err)
	}
	items, err := u.repo.ListMembers(ctx, workspaceID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return items, nil
}

func (u *TeamUsecase) SetMemberRole(ctx context.Context, workspaceID, operatorID, targetID int64, role string) error {
	if !domain.ValidRole(role) {
		return apperr.BadRequest("role 仅支持 admin / member")
	}
	if targetID == operatorID {
		return apperr.Conflict("不能修改自己的角色")
	}
	if err := u.repo.SetMemberRole(ctx, workspaceID, targetID, role); err != nil {
		return memberErr(err)
	}
	return nil
}

func (u *TeamUsecase) RemoveMember(ctx context.Context, workspaceID, operatorID, targetID int64) error {
	if targetID == operatorID {
		return apperr.Conflict("不能移除自己")
	}
	if err := u.repo.RemoveMember(ctx, workspaceID, targetID); err != nil {
		return memberErr(err)
	}
	return nil
}

func memberErr(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return apperr.NotFound("成员不存在")
	}
	return apperr.Internal(err)
}

func (u *TeamUsecase) Invitations(ctx context.Context, workspaceID int64) ([]domain.Invitation, error) {
	items, err := u.repo.ListPending(ctx, workspaceID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	now := u.now()
	for i := range items {
		items[i].Status = items[i].Effective(now)
	}
	return items, nil
}

// Invite 邀请一个邮箱加入空间；该邮箱已有待处理邀请时视为重发（新 token、覆盖角色）。
func (u *TeamUsecase) Invite(ctx context.Context, workspaceID int64, rawEmail, role, baseURL string) (*InviteResult, error) {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return nil, err
	}
	if !domain.ValidRole(role) {
		return nil, apperr.BadRequest("role 仅支持 admin / member")
	}
	ws, err := u.workspaces.Get(ctx, workspaceID)
	if err != nil {
		return nil, wsErr(err)
	}
	if existing, err := u.users.GetByEmail(ctx, email); err == nil {
		if existing.IsSuper {
			return nil, apperr.BadRequest("该邮箱属于超级管理员，已拥有全部工作空间")
		}
		if _, err := u.repo.MemberRole(ctx, workspaceID, existing.ID); err == nil {
			return nil, apperr.Conflict("该用户已是工作空间成员")
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, apperr.Internal(err)
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, apperr.Internal(err)
	}

	token, err := secret.RandomHex(32)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	expires := u.now().Add(InviteTTL)
	operator := reqctx.Operator(ctx)
	inv, err := u.repo.GetPendingByEmail(ctx, workspaceID, email)
	switch {
	case err == nil:
		inv, err = u.repo.Refresh(ctx, inv.ID, hashToken(token), role, operator, expires)
	case errors.Is(err, domain.ErrNotFound):
		inv, err = u.repo.Create(ctx, workspaceID, email, role, hashToken(token), operator, expires)
	}
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, apperr.Conflict("该邮箱已有待处理邀请，请稍后重试")
		}
		return nil, apperr.Internal(err)
	}
	return u.deliver(ctx, inv, ws.Name, token, baseURL)
}

// Resend 重发：刷新 token 与有效期后重新发送邮件。
func (u *TeamUsecase) Resend(ctx context.Context, workspaceID, id int64, baseURL string) (*InviteResult, error) {
	inv, err := u.repo.Get(ctx, id, workspaceID)
	if err != nil {
		return nil, inviteErr(err)
	}
	if inv.Status != domain.InvitePending {
		return nil, apperr.Conflict("该邀请已处理，无法重发")
	}
	ws, err := u.workspaces.Get(ctx, workspaceID)
	if err != nil {
		return nil, wsErr(err)
	}
	token, err := secret.RandomHex(32)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	inv, err = u.repo.Refresh(ctx, id, hashToken(token), inv.Role, reqctx.Operator(ctx), u.now().Add(InviteTTL))
	if err != nil {
		return nil, inviteErr(err)
	}
	return u.deliver(ctx, inv, ws.Name, token, baseURL)
}

func (u *TeamUsecase) Revoke(ctx context.Context, workspaceID, id int64) error {
	if err := u.repo.Revoke(ctx, id, workspaceID); err != nil {
		return inviteErr(err)
	}
	return nil
}

func inviteErr(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return apperr.NotFound("邀请不存在或已处理")
	}
	return apperr.Internal(err)
}

// publicBase 站点地址：系统设置优先，其次调用方传入（浏览器当前地址）。
func (u *TeamUsecase) publicBase(fromRequest string) (string, error) {
	base := ""
	if u.baseURL != nil {
		base = strings.TrimSpace(u.baseURL())
	}
	if base == "" {
		base = strings.TrimSpace(fromRequest)
	}
	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", apperr.BadRequest("缺少有效的站点地址，无法生成邀请链接")
	}
	return strings.TrimRight(base, "/"), nil
}

// deliver 生成链接并发信。发信失败只记录原因并随结果返回，邀请本身保留（可复制链接或重发）。
func (u *TeamUsecase) deliver(ctx context.Context, inv *domain.Invitation, workspaceName, token, baseURL string) (*InviteResult, error) {
	base, err := u.publicBase(baseURL)
	if err != nil {
		return nil, err
	}
	link := base + "/invitations/" + token
	res := &InviteResult{Invitation: inv, InviteURL: link}
	var sendErr error
	if c, ok := u.mailer.(interface{ Configured() bool }); u.mailer == nil || (ok && !c.Configured()) {
		sendErr = errors.New("未配置邮件服务")
	} else {
		sendErr = u.mailer.Send(ctx, inv.Email, inviteSubject(inv.InvitedBy, workspaceName),
			inviteHTML(inv, workspaceName, link), inviteText(inv, workspaceName, link))
	}
	msg := ""
	if sendErr != nil {
		msg = sendErr.Error()
		res.SendError = msg
	} else {
		res.EmailSent = true
	}
	if err := u.repo.MarkSent(ctx, inv.ID, msg); err != nil {
		return nil, apperr.Internal(err)
	}
	if res.EmailSent {
		now := u.now()
		inv.LastSentAt = &now
		inv.LastSendError = ""
	} else {
		inv.LastSendError = msg
	}
	return res, nil
}

func roleLabel(role string) string {
	if role == domain.RoleAdmin {
		return "管理员"
	}
	return "成员"
}

func inviteSubject(inviter, workspaceName string) string {
	return fmt.Sprintf("%s 邀请你加入工作空间「%s」", inviter, workspaceName)
}

func inviteText(inv *domain.Invitation, workspaceName, link string) string {
	return fmt.Sprintf("%s 邀请你以「%s」身份加入 AiOne LLM Hub 的工作空间「%s」。\n\n打开以下链接接受邀请（%s 前有效）：\n%s\n\n如非本人操作请忽略此邮件。",
		inv.InvitedBy, roleLabel(inv.Role), workspaceName, inv.ExpiresAt.Format("2006-01-02 15:04"), link)
}

func inviteHTML(inv *domain.Invitation, workspaceName, link string) string {
	return fmt.Sprintf(`<div style="font-family:sans-serif;line-height:1.6;color:#111">
<p><b>%s</b> 邀请你以「%s」身份加入 AiOne LLM Hub 的工作空间「%s」。</p>
<p><a href="%s" style="display:inline-block;padding:10px 20px;background:#111;color:#fff;border-radius:6px;text-decoration:none">接受邀请</a></p>
<p style="color:#666;font-size:13px">链接 %s 前有效，仅限一次使用。按钮无法点击时请复制：<br>%s</p>
<p style="color:#666;font-size:13px">如非本人操作请忽略此邮件。</p></div>`,
		html.EscapeString(inv.InvitedBy), roleLabel(inv.Role), html.EscapeString(workspaceName),
		html.EscapeString(link), inv.ExpiresAt.Format("2006-01-02 15:04"), html.EscapeString(link))
}

// byToken 按 token 取有效（待处理且未过期）的邀请。
func (u *TeamUsecase) byToken(ctx context.Context, token string) (*domain.Invitation, error) {
	inv, err := u.repo.GetByTokenHash(ctx, hashToken(token))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperr.NotFound("邀请不存在")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	switch inv.Effective(u.now()) {
	case domain.InvitePending:
		return inv, nil
	case domain.InviteExpired:
		return nil, apperr.New(http.StatusGone, "gone", "邀请已过期，请联系管理员重新发送")
	default:
		return nil, apperr.New(http.StatusGone, "gone", "邀请已失效")
	}
}

func (u *TeamUsecase) Preview(ctx context.Context, token string) (*InvitationPreview, error) {
	inv, err := u.byToken(ctx, token)
	if err != nil {
		return nil, err
	}
	_, err = u.users.GetByEmail(ctx, inv.Email)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, apperr.Internal(err)
	}
	return &InvitationPreview{
		WorkspaceName: inv.WorkspaceName, Email: inv.Email, Role: inv.Role, InvitedBy: inv.InvitedBy,
		ExpiresAt: inv.ExpiresAt, UserExists: err == nil,
	}, nil
}

// Register 凭邀请 token 用被邀请邮箱注册新账号并加入空间。token 即邮箱所有权证明，无需再发验证码。
func (u *TeamUsecase) Register(ctx context.Context, token, username, displayName, password string) (*domain.AdminUser, error) {
	inv, err := u.byToken(ctx, token)
	if err != nil {
		return nil, err
	}
	username, displayName = strings.TrimSpace(username), strings.TrimSpace(displayName)
	if err := ValidateCredentials(username, password); err != nil {
		return nil, err
	}
	if displayName == "" {
		return nil, apperr.BadRequest("姓名不能为空")
	}
	if _, err := u.users.GetByEmail(ctx, inv.Email); err == nil {
		return nil, apperr.Conflict("该邮箱已注册，请登录后接受邀请")
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, apperr.Internal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	user, err := u.repo.AcceptWithNewUser(ctx, inv, username, displayName, string(hash))
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, apperr.Conflict("用户名已被占用")
		}
		if errors.Is(err, domain.ErrNotFound) { // 并发下邀请已被使用
			return nil, apperr.New(http.StatusGone, "gone", "邀请已失效")
		}
		return nil, apperr.Internal(err)
	}
	return user, nil
}

// Accept 已登录账号接受邀请。账号已有邮箱时必须与被邀请邮箱一致；尚无邮箱（存量账号）则绑定被邀请邮箱。
func (u *TeamUsecase) Accept(ctx context.Context, token string, userID int64) (int64, error) {
	inv, err := u.byToken(ctx, token)
	if err != nil {
		return 0, err
	}
	user, err := u.users.Get(ctx, userID)
	if err != nil {
		return 0, userErr(err)
	}
	if user.IsSuper {
		return 0, apperr.BadRequest("超级管理员拥有全部工作空间，无需加入")
	}
	bind := ""
	switch {
	case user.Email == "":
		if other, err := u.users.GetByEmail(ctx, inv.Email); err == nil && other.ID != user.ID {
			return 0, apperr.Conflict("该邮箱已属于其他账号，请使用对应账号登录")
		}
		bind = inv.Email
	case !strings.EqualFold(user.Email, inv.Email):
		return 0, apperr.Forbidden("该邀请发送给 " + inv.Email + "，请使用对应账号登录")
	}
	if err := u.repo.AcceptExisting(ctx, inv, user.ID, bind); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return 0, apperr.Conflict("该邮箱已属于其他账号")
		}
		if errors.Is(err, domain.ErrNotFound) {
			return 0, apperr.New(http.StatusGone, "gone", "邀请已失效")
		}
		return 0, apperr.Internal(err)
	}
	return inv.WorkspaceID, nil
}
