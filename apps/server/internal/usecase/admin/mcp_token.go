package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"aione-llm-hub/server/internal/domain"
	"aione-llm-hub/server/internal/pkg/apperr"
	"aione-llm-hub/server/internal/pkg/reqctx"
	"aione-llm-hub/server/internal/pkg/secret"
	"aione-llm-hub/server/internal/usecase/port"
)

// mcpTouchInterval 最近使用时间的写库节流间隔。
const mcpTouchInterval = time.Minute

// McpPrincipal MCP 鉴权通过后的调用主体：令牌及其所属用户。
type McpPrincipal struct {
	Token domain.McpToken
	User  domain.AdminUser
}

// McpTokenUsecase MCP 管理令牌用例（管理接口的工作空间取自 ctx）。
type McpTokenUsecase struct {
	repo       port.McpTokenRepository
	users      port.AdminUserRepository
	workspaces port.WorkspaceRepository
	members    *MembershipUsecase
	sealKey    string // 令牌密文的加密密钥来源（SESSION_SECRET）；为空则不保存密文，令牌无法再次查看
	now        func() time.Time
}

// mcpSealPurpose 令牌密文的密钥派生用途标识。
const mcpSealPurpose = "mcp-token"

// SetSealKey 注入令牌密文的加密密钥来源。
func (u *McpTokenUsecase) SetSealKey(k string) { u.sealKey = k }

func NewMcpTokenUsecase(repo port.McpTokenRepository, users port.AdminUserRepository,
	workspaces port.WorkspaceRepository, members *MembershipUsecase) *McpTokenUsecase {
	return &McpTokenUsecase{repo: repo, users: users, workspaces: workspaces, members: members, now: time.Now}
}

func hashMcpToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (u *McpTokenUsecase) List(ctx context.Context) ([]domain.McpToken, error) {
	items, err := u.repo.List(ctx)
	return items, mapRepoErr(err, "", "")
}

// Create 以 userID 的名义签发令牌，返回令牌与一次性明文。
func (u *McpTokenUsecase) Create(ctx context.Context, userID int64, name string, expireAt *time.Time) (*domain.McpToken, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, "", apperr.BadRequest("name 不能为空")
	}
	if expireAt != nil && !expireAt.After(u.now()) {
		return nil, "", apperr.BadRequest("过期时间必须晚于当前时间")
	}
	rnd, err := secret.RandomHex(24)
	if err != nil {
		return nil, "", apperr.Internal(err)
	}
	raw := domain.McpTokenPrefix + rnd
	enc := ""
	if u.sealKey != "" {
		if enc, err = secret.Seal(mcpSealPurpose, u.sealKey, raw); err != nil {
			return nil, "", apperr.Internal(err)
		}
	}
	t, err := u.repo.Create(ctx, &domain.McpToken{
		UserID: userID, Name: name, TokenPrefix: raw[:len(domain.McpTokenPrefix)+6],
		ExpireAt: expireAt, CreatedBy: reqctx.Operator(ctx), Enc: enc,
	}, hashMcpToken(raw))
	if err != nil {
		return nil, "", mapRepoErr(err, "", "令牌冲突，请重试")
	}
	return t, raw, nil
}

// Reveal 返回令牌完整值，仅令牌所属用户或超级管理员可查看（令牌继承签发者权限，不能让其他管理员借此提权）。
func (u *McpTokenUsecase) Reveal(ctx context.Context, callerID int64, callerIsSuper bool, id int64) (string, error) {
	t, err := u.repo.Get(ctx, id)
	if err != nil {
		return "", mapRepoErr(err, "令牌不存在", "")
	}
	if !callerIsSuper && t.UserID != callerID {
		return "", apperr.Forbidden("仅令牌所属用户或超级管理员可查看")
	}
	if t.Enc == "" {
		return "", apperr.BadRequest("该令牌创建于旧版本，无法再次查看，请重新创建")
	}
	raw, err := secret.Open(mcpSealPurpose, u.sealKey, t.Enc)
	if err != nil {
		return "", apperr.BadRequest("令牌无法解密（加密密钥已变更），请重新创建")
	}
	return raw, nil
}

func (u *McpTokenUsecase) SetStatus(ctx context.Context, id int64, status string) error {
	if status != domain.StatusActive && status != domain.StatusDisabled {
		return apperr.BadRequest("status 仅支持 active / disabled")
	}
	return mapRepoErr(u.repo.SetStatus(ctx, id, status), "令牌不存在", "")
}

func (u *McpTokenUsecase) Delete(ctx context.Context, id int64) error {
	return mapRepoErr(u.repo.Delete(ctx, id), "令牌不存在", "")
}

// Authenticate 校验令牌明文并实时校验所属用户与工作空间；任一失败均返回统一的 401，不暴露原因。
func (u *McpTokenUsecase) Authenticate(ctx context.Context, raw string) (*McpPrincipal, error) {
	deny := apperr.Unauthorized("令牌无效")
	if !strings.HasPrefix(raw, domain.McpTokenPrefix) {
		return nil, deny
	}
	t, err := u.repo.FindByHash(ctx, hashMcpToken(raw))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, deny
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	now := u.now()
	if !t.Usable(now) {
		return nil, deny
	}
	user, err := u.users.Get(ctx, t.UserID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, deny
	}
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if user.Status != domain.StatusActive {
		return nil, deny
	}
	if _, err := u.workspaces.Get(ctx, t.WorkspaceID); err != nil { // 空间已删除（软删除）则令牌随之失效
		if errors.Is(err, domain.ErrNotFound) {
			return nil, deny
		}
		return nil, apperr.Internal(err)
	}
	ok, err := u.members.CanAccess(ctx, user.ID, user.IsSuper, t.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, deny
	}
	if t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) >= mcpTouchInterval {
		_ = u.repo.Touch(ctx, t.ID, now) // 尽力而为，不影响调用
	}
	return &McpPrincipal{Token: *t, User: *user}, nil
}
