package authx

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/httpx"
)

// TokenParser parses an access token.
type TokenParser interface {
	ParseAccess(token string) (*Claims, error)
}

// UserState is the live user record loaded on each authenticated request.
type UserState struct {
	ID          int64
	Username    string
	DisplayName string
	Role        string
	Enabled     bool
}

// UserLoader loads the live user state for an access token's user id.
type UserLoader interface {
	LoadAuthUser(ctx context.Context, userID int64) (*UserState, error)
}

// Authenticator is the global chi middleware that turns a Bearer token into
// an AuthContext. Missing Authorization headers pass through anonymously so
// public routes keep working; malformed or invalid tokens fail with 401.
type Authenticator struct {
	parser TokenParser
	loader UserLoader
	logger *slog.Logger
}

// NewAuthenticator builds the middleware.
func NewAuthenticator(parser TokenParser, loader UserLoader, logger *slog.Logger) *Authenticator {
	if logger == nil {
		logger = slog.Default()
	}
	return &Authenticator{parser: parser, loader: loader, logger: logger}
}

// Middleware implements the chi middleware.
func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	if a == nil || a.parser == nil || a.loader == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if header == "" {
			next.ServeHTTP(w, r)
			return
		}
		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			httpx.WriteError(w, r, apperr.Unauthorized("Authorization 头格式无效"))
			return
		}
		claims, err := a.parser.ParseAccess(strings.TrimSpace(parts[1]))
		if err != nil {
			httpx.WriteError(w, r, apperr.Unauthorized("登录已过期，请重新登录"))
			return
		}
		user, err := a.loader.LoadAuthUser(r.Context(), claims.UserID)
		if err != nil || user == nil || !user.Enabled || !ValidRole(user.Role) {
			httpx.WriteError(w, r, apperr.Unauthorized("账号不可用，请重新登录"))
			return
		}
		ac := &AuthContext{
			UserID:      user.ID,
			Username:    user.Username,
			DisplayName: user.DisplayName,
			Role:        user.Role,
			Permissions: NewPermSet(PermissionsForRole(user.Role)),
		}
		next.ServeHTTP(w, r.WithContext(WithAuth(r.Context(), ac)))
	})
}

// RequireAuth is a huma middleware requiring an authenticated caller.
func RequireAuth() func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if FromContext(ctx.Context()) == nil {
			writeHumaError(ctx, apperr.Unauthorized("请先登录"))
			return
		}
		next(ctx)
	}
}

// RequirePerm is a huma middleware requiring a permission code.
func RequirePerm(code string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		ac := FromContext(ctx.Context())
		if ac == nil {
			ctx.SetStatus(http.StatusUnauthorized)
			writeHumaError(ctx, apperr.Unauthorized("请先登录"))
			return
		}
		if !ac.Can(code) {
			ctx.SetStatus(http.StatusForbidden)
			writeHumaError(ctx, apperr.Forbidden("没有权限执行此操作"))
			return
		}
		next(ctx)
	}
}

func writeHumaError(ctx huma.Context, err *apperr.Error) {
	e := err
	if e.TraceID == "" {
		e = e.WithTrace(httpx.TraceFrom(ctx.Context()))
	}
	body, mErr := json.Marshal(e)
	if mErr != nil {
		return
	}
	ctx.SetHeader("Content-Type", "application/json; charset=utf-8")
	ctx.SetStatus(e.GetStatus())
	_, _ = ctx.BodyWriter().Write(body)
}

// Protect wraps a plain http.HandlerFunc with auth + permission checks for
// routes registered directly on chi (file streaming, PDFs).
func Protect(perm string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac := FromContext(r.Context())
		if ac == nil {
			httpx.WriteError(w, r, apperr.Unauthorized("请先登录"))
			return
		}
		if perm != "" && !ac.Can(perm) {
			httpx.WriteError(w, r, apperr.Forbidden("没有权限执行此操作"))
			return
		}
		next(w, r)
	}
}

// RequireAny is Protect with any-of permission semantics.
func RequireAny(perms []string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac := FromContext(r.Context())
		if ac == nil {
			httpx.WriteError(w, r, apperr.Unauthorized("请先登录"))
			return
		}
		for _, p := range perms {
			if ac.Can(p) {
				next(w, r)
				return
			}
		}
		httpx.WriteError(w, r, apperr.Forbidden("没有权限执行此操作"))
	}
}
