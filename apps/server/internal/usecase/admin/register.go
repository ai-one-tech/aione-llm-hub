package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/pkg/session"
	"aione-llm-hub/server/internal/usecase/port"
)

const (
	codeTTL         = 10 * time.Minute
	codeCooldown    = 60 * time.Second // 同邮箱重发冷却
	codeMaxAttempts = 5
	registerTTL     = 15 * time.Minute
	registerPrefix  = "reg:" // 注册令牌的主体前缀；用户名不允许含冒号，因此不可能被当作登录会话使用
)

var personalCodeRe = regexp.MustCompile(`[^a-z0-9_-]+`)

// RoleSetter 设置成员在空间内的角色。
type RoleSetter interface {
	SetMemberRole(ctx context.Context, workspaceID, userID int64, role string) error
}

// RegisterUsecase 邮箱验证码注册/登录：已有账号验证码直登，新邮箱完善用户名密码后建号，并自动创建个人工作空间。
type RegisterUsecase struct {
	users      port.AdminUserRepository
	codes      port.EmailCodeRepository
	mailer     port.Mailer
	workspaces port.WorkspaceRepository
	members    port.MembershipRepository
	roles      RoleSetter
	signer     *session.Signer
	now        func() time.Time
}

func NewRegisterUsecase(users port.AdminUserRepository, codes port.EmailCodeRepository, mailer port.Mailer,
	workspaces port.WorkspaceRepository, members port.MembershipRepository, roles RoleSetter, signer *session.Signer) *RegisterUsecase {
	return &RegisterUsecase{users: users, codes: codes, mailer: mailer, workspaces: workspaces, members: members, roles: roles, signer: signer, now: time.Now}
}

// VerifyResult 验证码校验结果：老用户直接返回 User；新用户返回 RegisterToken 进入完善信息步骤。
type VerifyResult struct {
	IsNewUser     bool
	User          *domain.AdminUser
	RegisterToken string
}

func normalizeEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if a, err := mail.ParseAddress(s); err != nil || a.Address != s || len(s) > 254 {
		return "", apperr.BadRequest("邮箱格式不正确")
	}
	return s, nil
}

func hashCode(email, code string) string {
	sum := sha256.Sum256([]byte(email + ":" + code))
	return hex.EncodeToString(sum[:])
}

func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// SendCode 发送验证码；不暴露邮箱是否已注册。
func (u *RegisterUsecase) SendCode(ctx context.Context, rawEmail string) error {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	last, err := u.codes.Latest(ctx, email)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return apperr.Internal(err)
	}
	if err == nil && u.now().Sub(last.CreatedAt) < codeCooldown {
		return apperr.New(429, "too_many_requests", "发送过于频繁，请稍后再试")
	}
	code, err := newCode()
	if err != nil {
		return apperr.Internal(err)
	}
	if err := u.codes.Create(ctx, email, hashCode(email, code), u.now().Add(codeTTL)); err != nil {
		return apperr.Internal(err)
	}
	minutes := int(codeTTL.Minutes())
	subject := "AiOne LLM Hub 验证码"
	text := fmt.Sprintf("您的验证码是 %s，%d 分钟内有效。如非本人操作请忽略此邮件。", code, minutes)
	html := fmt.Sprintf(`<p>您的验证码是 <b style="font-size:20px;letter-spacing:4px">%s</b>，%d 分钟内有效。</p><p>如非本人操作请忽略此邮件。</p>`, code, minutes)
	if err := u.mailer.Send(ctx, email, subject, html, text); err != nil {
		slog.Error("验证码邮件发送失败", "err", err)
		return apperr.New(502, "bad_gateway", "验证码邮件发送失败，请稍后重试").Wrap(err)
	}
	_ = u.codes.DeleteStale(ctx) // 顺带清理过期数据，失败不影响发送
	return nil
}

// VerifyCode 校验验证码。已有账号返回该用户（直登）；否则签发注册令牌。
func (u *RegisterUsecase) VerifyCode(ctx context.Context, rawEmail, code string) (*VerifyResult, error) {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return nil, err
	}
	rec, err := u.codes.Latest(ctx, email)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && (rec.ConsumedAt != nil || !rec.ExpiresAt.After(u.now()))) {
		return nil, apperr.BadRequest("验证码不存在或已过期，请重新发送")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if rec.Attempts >= codeMaxAttempts {
		return nil, apperr.BadRequest("验证码错误次数过多，请重新发送")
	}
	if subtle.ConstantTimeCompare([]byte(rec.CodeHash), []byte(hashCode(email, strings.TrimSpace(code)))) != 1 {
		if err := u.codes.AddAttempt(ctx, rec.ID); err != nil {
			return nil, apperr.Internal(err)
		}
		return nil, apperr.BadRequest("验证码错误")
	}
	if err := u.codes.Consume(ctx, rec.ID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, apperr.BadRequest("验证码不存在或已过期，请重新发送")
		}
		return nil, apperr.Internal(err)
	}

	user, err := u.users.GetByEmail(ctx, email)
	switch {
	case err == nil:
		if user.Status != domain.StatusActive {
			return nil, apperr.Forbidden("账号已停用")
		}
		_ = u.users.TouchLogin(ctx, user.ID)
		return &VerifyResult{User: user}, nil
	case errors.Is(err, domain.ErrNotFound):
		return &VerifyResult{IsNewUser: true, RegisterToken: u.signer.Issue(registerPrefix+email, registerTTL)}, nil
	default:
		return nil, apperr.Internal(err)
	}
}

// Complete 凭注册令牌完成注册：建号 + 个人工作空间，返回新用户。
func (u *RegisterUsecase) Complete(ctx context.Context, token, username, password string) (*domain.AdminUser, error) {
	subject, err := u.signer.Verify(token)
	email, ok := strings.CutPrefix(subject, registerPrefix)
	if err != nil || !ok {
		return nil, apperr.BadRequest("注册凭证无效或已过期，请重新验证邮箱")
	}
	username = strings.TrimSpace(username)
	if !usernameRe.MatchString(username) {
		return nil, apperr.BadRequest("用户名需为 2~63 位字母、数字、下划线、点、@ 或连字符，且以字母或数字开头")
	}
	if err := validPassword(password); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	user, err := u.users.CreateWithEmail(ctx, username, username, email, string(hash), "self-register")
	if errors.Is(err, domain.ErrConflict) {
		// 邮箱与用户名都有唯一约束，区分提示
		if _, e := u.users.GetByEmail(ctx, email); e == nil {
			return nil, apperr.Conflict("该邮箱已注册，请直接登录")
		}
		return nil, apperr.Conflict("用户名已存在")
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if err := u.createPersonalWorkspace(reqctx.WithOperator(ctx, username), user); err != nil {
		// 账号已建成，空间可由管理员补分配；不阻断注册
		slog.Error("创建个人工作空间失败", "user", username, "err", err)
	}
	_ = u.users.TouchLogin(ctx, user.ID)
	return user, nil
}

// createPersonalWorkspace 以用户名派生 code，冲突时追加随机后缀重试。
func (u *RegisterUsecase) createPersonalWorkspace(ctx context.Context, user *domain.AdminUser) error {
	base := "u-" + personalCodeRe.ReplaceAllString(strings.ToLower(user.Username), "-")
	if len(base) > 48 {
		base = base[:48]
	}
	name := user.Username + " 的空间"
	code := base
	for i := 0; i < 5; i++ {
		ws, err := u.workspaces.Create(ctx, code, name, user.Username)
		if errors.Is(err, domain.ErrConflict) {
			b := make([]byte, 2)
			_, _ = rand.Read(b)
			code = base + "-" + hex.EncodeToString(b)
			continue
		}
		if err != nil {
			return err
		}
		if err := u.members.SetUserWorkspaces(ctx, user.ID, []int64{ws.ID}); err != nil {
			return err
		}
		// 创建者是自己个人空间的管理员：可编辑、删除、管理成员
		return u.roles.SetMemberRole(ctx, ws.ID, user.ID, domain.RoleAdmin)
	}
	return errors.New("工作空间 code 多次冲突")
}
