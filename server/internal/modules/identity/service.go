package identity

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/audit"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/clock"
)

// Service implements authentication and user administration.
type Service struct {
	store         *Store
	jwt           *authx.JWTManager
	now           clock.Clock
	serverVersion string
	limiter       *failureLimiter
	audit         *audit.Writer
}

// NewService builds the identity service.
func NewService(store *Store, jwt *authx.JWTManager, now clock.Clock, serverVersion string, auditWriter *audit.Writer) *Service {
	if now == nil {
		now = clock.System{}
	}
	return &Service{
		store:         store,
		jwt:           jwt,
		now:           now,
		serverVersion: serverVersion,
		limiter:       newFailureLimiter(10, 5*time.Minute),
		audit:         auditWriter,
	}
}

func (s *Service) writeAudit(ctx context.Context, action, resource, resourceID string, detail any) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Write(ctx, s.store.db, audit.ActorFrom(ctx), audit.Entry{
		Action: action, Resource: resource, ResourceID: resourceID, Detail: detail,
	})
}

// LoadAuthUser implements authx.UserLoader.
func (s *Service) LoadAuthUser(ctx context.Context, userID int64) (*authx.UserState, error) {
	u, err := s.store.FindUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &authx.UserState{
		ID:          u.ID,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Role:        u.Role,
		Enabled:     u.Enabled,
	}, nil
}

// Login verifies credentials and issues a token pair.
func (s *Service) Login(ctx context.Context, in LoginInput) (*LoginResult, error) {
	username := strings.TrimSpace(in.Username)
	if username == "" {
		return nil, apperr.ValidationField("username", "请输入用户名")
	}
	if in.Password == "" {
		return nil, apperr.ValidationField("password", "请输入密码")
	}
	limitKey := strings.ToLower(username) + "|" + in.IP
	if !s.limiter.Allowed(limitKey) {
		return nil, apperr.RateLimited("登录失败次数过多，请稍后再试")
	}
	u, err := s.store.FindUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			s.limiter.Fail(limitKey)
			return nil, apperr.Unauthorized("用户名或密码错误")
		}
		return nil, apperr.Internal("登录失败").WithCause(err)
	}
	ok, err := authx.VerifyPassword(in.Password, u.PasswordHash)
	if err != nil || !ok {
		s.limiter.Fail(limitKey)
		return nil, apperr.Unauthorized("用户名或密码错误")
	}
	if !u.Enabled {
		return nil, apperr.Unauthorized("账号已停用，请联系管理员")
	}
	s.limiter.Reset(limitKey)
	res, err := s.issuePair(ctx, *u, in.DeviceID, in.DeviceName, in.IP, 0)
	if err != nil {
		return nil, err
	}
	_ = s.store.TouchLastLogin(ctx, u.ID)
	now := s.now.Now()
	u.LastLoginAt = &now
	res.User = u.ToDTO()
	return res, nil
}

func (s *Service) issuePair(ctx context.Context, u User, deviceID, deviceName, ip string, rotateFrom int64) (*LoginResult, error) {
	access, accessExp, err := s.jwt.IssueAccess(u.ID, u.Role)
	if err != nil {
		return nil, apperr.Internal("签发令牌失败").WithCause(err)
	}
	refresh, _, refreshExp, err := s.jwt.IssueRefresh(u.ID, u.Role)
	if err != nil {
		return nil, apperr.Internal("签发令牌失败").WithCause(err)
	}
	row := RefreshTokenRow{
		UserID:     u.ID,
		TokenHash:  authx.HashToken(refresh),
		DeviceID:   truncate(deviceID, 128),
		DeviceName: truncate(deviceName, 128),
		IP:         truncate(ip, 64),
		ExpiresAt:  refreshExp,
	}
	if rotateFrom > 0 {
		if err := s.store.RotateRefresh(ctx, rotateFrom, row); err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, apperr.Unauthorized("登录已失效，请重新登录")
			}
			return nil, apperr.Internal("刷新令牌失败").WithCause(err)
		}
	} else if err := s.store.InsertRefreshToken(ctx, row); err != nil {
		return nil, apperr.Internal("保存令牌失败").WithCause(err)
	}
	ttl := int(time.Until(accessExp).Seconds())
	if ttl <= 0 {
		ttl = int(s.jwt.AccessTTL().Seconds())
	}
	return &LoginResult{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    ttl,
		User:         u.ToDTO(),
	}, nil
}

// Refresh rotates a refresh token into a new token pair.
func (s *Service) Refresh(ctx context.Context, in RefreshInput) (*LoginResult, error) {
	if strings.TrimSpace(in.RefreshToken) == "" {
		return nil, apperr.Unauthorized("缺少刷新令牌")
	}
	claims, err := s.jwt.ParseRefresh(in.RefreshToken)
	if err != nil {
		return nil, apperr.Unauthorized("登录已失效，请重新登录")
	}
	hash := authx.HashToken(in.RefreshToken)
	rec, err := s.store.FindRefreshToken(ctx, hash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.Unauthorized("登录已失效，请重新登录")
		}
		return nil, apperr.Internal("读取令牌失败").WithCause(err)
	}
	if rec.RevokedAt != nil {
		return nil, apperr.Unauthorized("登录已失效，请重新登录")
	}
	if !rec.ExpiresAt.After(s.now.Now()) {
		return nil, apperr.Unauthorized("登录已过期，请重新登录")
	}
	if rec.UserID != claims.UserID {
		return nil, apperr.Unauthorized("登录已失效，请重新登录")
	}
	u, err := s.store.FindUserByID(ctx, rec.UserID)
	if err != nil || !u.Enabled || !authx.ValidRole(u.Role) {
		return nil, apperr.Unauthorized("账号不可用，请重新登录")
	}
	deviceID := in.DeviceID
	if deviceID == "" {
		deviceID = rec.DeviceID
	}
	deviceName := in.DeviceName
	if deviceName == "" {
		deviceName = rec.DeviceName
	}
	return s.issuePair(ctx, *u, deviceID, deviceName, in.IP, rec.ID)
}

// Logout revokes a refresh token (idempotent).
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return nil
	}
	return s.store.RevokeRefreshByHash(ctx, authx.HashToken(refreshToken))
}

// Me returns the current user with effective permissions.
func (s *Service) Me(ctx context.Context, userID int64) (*MeDTO, error) {
	u, err := s.store.FindUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.Unauthorized("用户不存在")
		}
		return nil, apperr.Internal("读取用户失败").WithCause(err)
	}
	return &MeDTO{
		User:          u.ToDTO(),
		Permissions:   authx.PermissionsForRole(u.Role),
		ServerVersion: s.serverVersion,
	}, nil
}

// ChangePassword lets a signed-in user change their own password.
func (s *Service) ChangePassword(ctx context.Context, userID int64, oldPassword, newPassword string) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	u, err := s.store.FindUserByID(ctx, userID)
	if err != nil {
		return apperr.NotFound("用户不存在")
	}
	ok, err := authx.VerifyPassword(oldPassword, u.PasswordHash)
	if err != nil || !ok {
		return apperr.ValidationField("old_password", "原密码不正确")
	}
	if oldPassword == newPassword {
		return apperr.ValidationField("new_password", "新密码不能与原密码相同")
	}
	hash, err := authx.HashPassword(newPassword)
	if err != nil {
		return apperr.Internal("密码加密失败").WithCause(err)
	}
	if err := s.store.UpdatePasswordSelf(ctx, u.ID, hash); err != nil {
		return apperr.Internal("保存密码失败").WithCause(err)
	}
	return nil
}

// ListUsers returns paged users.
func (s *Service) ListUsers(ctx context.Context, q string, offset, limit int) ([]UserDTO, int64, error) {
	users, total, err := s.store.ListUsers(ctx, q, offset, limit)
	if err != nil {
		return nil, 0, apperr.Internal("查询用户失败").WithCause(err)
	}
	out := make([]UserDTO, 0, len(users))
	for _, u := range users {
		out = append(out, u.ToDTO())
	}
	return out, total, nil
}

// CreateUser creates a new user (admin).
func (s *Service) CreateUser(ctx context.Context, in CreateUserInput) (*UserDTO, error) {
	username := strings.TrimSpace(in.Username)
	if !validUsername(username) {
		return nil, apperr.ValidationField("username", "用户名须为 3-32 位字母、数字、下划线、点或短横线")
	}
	displayName := strings.TrimSpace(in.DisplayName)
	if displayName == "" {
		displayName = username
	}
	if utf8.RuneCountInString(displayName) > 64 {
		return nil, apperr.ValidationField("display_name", "显示名不能超过 64 个字符")
	}
	role := normalizeRole(in.Role)
	if role == "" {
		return nil, apperr.ValidationField("role", "角色无效")
	}
	if err := validatePassword(in.Password); err != nil {
		return nil, err
	}
	hash, err := authx.HashPassword(in.Password)
	if err != nil {
		return nil, apperr.Internal("密码加密失败").WithCause(err)
	}
	id, err := s.store.CreateUser(ctx, User{
		Username:           username,
		DisplayName:        displayName,
		PasswordHash:       hash,
		Role:               role,
		Enabled:            in.Enabled,
		MustChangePassword: in.MustChangePassword,
	})
	if err != nil {
		if errors.Is(err, ErrDuplicateUsername) {
			return nil, apperr.Conflict("用户名已存在")
		}
		return nil, apperr.Internal("创建用户失败").WithCause(err)
	}
	u, err := s.store.FindUserByID(ctx, id)
	if err != nil {
		return nil, apperr.Internal("读取用户失败").WithCause(err)
	}
	dto := u.ToDTO()
	s.writeAudit(ctx, audit.ActionCreate, "sys_user", dto.ID, map[string]any{"username": dto.Username, "role": dto.Role})
	return &dto, nil
}

// UpdateUser updates a user (admin).
func (s *Service) UpdateUser(ctx context.Context, actorID, id int64, in UpdateUserInput) (*UserDTO, error) {
	u, err := s.store.FindUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("用户不存在")
		}
		return nil, apperr.Internal("读取用户失败").WithCause(err)
	}
	displayName := strings.TrimSpace(in.DisplayName)
	if displayName == "" {
		return nil, apperr.ValidationField("display_name", "显示名不能为空")
	}
	if utf8.RuneCountInString(displayName) > 64 {
		return nil, apperr.ValidationField("display_name", "显示名不能超过 64 个字符")
	}
	role := normalizeRole(in.Role)
	if role == "" {
		return nil, apperr.ValidationField("role", "角色无效")
	}
	if id == actorID && (!in.Enabled || role != authx.RoleAdmin) {
		return nil, apperr.Conflict("不能停用或降级当前登录的管理员账号")
	}
	if u.Role == authx.RoleAdmin && u.Enabled && (role != authx.RoleAdmin || !in.Enabled) {
		adminCount, err := s.store.CountEnabledAdmins(ctx)
		if err != nil {
			return nil, apperr.Internal("校验管理员数量失败").WithCause(err)
		}
		if adminCount <= 1 {
			return nil, apperr.Conflict("系统至少需要保留一个启用的管理员")
		}
	}
	if err := s.store.UpdateUser(ctx, id, UpdateUserInput{
		DisplayName:        displayName,
		Role:               role,
		Enabled:            in.Enabled,
		MustChangePassword: in.MustChangePassword,
	}); err != nil {
		return nil, apperr.Internal("更新用户失败").WithCause(err)
	}
	if !in.Enabled || role != u.Role {
		_ = s.store.RevokeAllForUser(ctx, id)
	}
	updated, err := s.store.FindUserByID(ctx, id)
	if err != nil {
		return nil, apperr.Internal("读取用户失败").WithCause(err)
	}
	dto := updated.ToDTO()
	s.writeAudit(ctx, audit.ActionUpdate, "sys_user", dto.ID, map[string]any{"role": dto.Role, "enabled": dto.Enabled, "display_name": dto.DisplayName})
	return &dto, nil
}

// ResetPassword resets a user's password (admin) and revokes their sessions.
func (s *Service) ResetPassword(ctx context.Context, id int64, newPassword string) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	hash, err := authx.HashPassword(newPassword)
	if err != nil {
		return apperr.Internal("密码加密失败").WithCause(err)
	}
	if err := s.store.UpdatePassword(ctx, id, hash, true); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("用户不存在")
		}
		return apperr.Internal("重置密码失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionPasswordReset, "sys_user", itoa(id), nil)
	return nil
}

func validatePassword(pw string) error {
	if utf8.RuneCountInString(pw) < 8 {
		return apperr.ValidationField("password", "密码长度至少 8 位")
	}
	if utf8.RuneCountInString(pw) > 72 {
		return apperr.ValidationField("password", "密码长度不能超过 72 位")
	}
	return nil
}

func normalizeRole(role string) string {
	r := strings.ToUpper(strings.TrimSpace(role))
	if authx.ValidRole(r) {
		return r
	}
	return ""
}

func validUsername(s string) bool {
	if len(s) < 3 || len(s) > 32 {
		return false
	}
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '.' || r == '-'
		if !ok {
			return false
		}
	}
	return true
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

// failureLimiter is an in-process fixed-window login failure limiter.
type failureLimiter struct {
	mu       sync.Mutex
	max      int
	window   time.Duration
	attempts map[string]*attemptWindow
	now      func() time.Time
}

type attemptWindow struct {
	count   int
	resetAt time.Time
}

func newFailureLimiter(max int, window time.Duration) *failureLimiter {
	return &failureLimiter{max: max, window: window, attempts: map[string]*attemptWindow{}, now: time.Now}
}

func (l *failureLimiter) Allowed(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.attempts[key]
	if !ok {
		return true
	}
	if l.now().After(w.resetAt) {
		delete(l.attempts, key)
		return true
	}
	return w.count < l.max
}

func (l *failureLimiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.attempts) > 10000 {
		for k, w := range l.attempts {
			if l.now().After(w.resetAt) {
				delete(l.attempts, k)
			}
		}
	}
	w, ok := l.attempts[key]
	if !ok || l.now().After(w.resetAt) {
		l.attempts[key] = &attemptWindow{count: 1, resetAt: l.now().Add(l.window)}
		return
	}
	w.count++
}

func (l *failureLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}
