package authx

import "context"

// AuthContext describes the authenticated caller of a request.
type AuthContext struct {
	UserID      int64
	Username    string
	DisplayName string
	Role        string
	Permissions PermSet
}

// Can reports whether the caller holds permission code.
func (a *AuthContext) Can(code string) bool {
	if a == nil || a.Permissions == nil {
		return false
	}
	return a.Permissions.Has(code)
}

type ctxKey int

const authKey ctxKey = iota

// WithAuth stores the caller in ctx.
func WithAuth(ctx context.Context, ac *AuthContext) context.Context {
	return context.WithValue(ctx, authKey, ac)
}

// FromContext returns the caller or nil for anonymous requests.
func FromContext(ctx context.Context) *AuthContext {
	if ctx == nil {
		return nil
	}
	if v, ok := ctx.Value(authKey).(*AuthContext); ok {
		return v
	}
	return nil
}

// Can reports whether the caller in ctx holds permission code.
func Can(ctx context.Context, code string) bool {
	return FromContext(ctx).Can(code)
}
