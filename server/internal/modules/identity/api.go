package identity

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/httpx"
	"docforge/server/internal/core/logging"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type loginRequest struct {
	Body struct {
		Username   string `json:"username,omitempty" doc:"用户名"`
		Password   string `json:"password,omitempty" doc:"密码"`
		DeviceID   string `json:"device_id,omitempty" doc:"设备标识"`
		DeviceName string `json:"device_name,omitempty" doc:"设备名称"`
	}
}

type refreshRequest struct {
	Body struct {
		RefreshToken string `json:"refresh_token,omitempty"`
		DeviceID     string `json:"device_id,omitempty"`
		DeviceName   string `json:"device_name,omitempty"`
	}
}

type logoutRequest struct {
	Body struct {
		RefreshToken string `json:"refresh_token,omitempty"`
	}
}

type changePasswordRequest struct {
	Body struct {
		OldPassword string `json:"old_password,omitempty"`
		NewPassword string `json:"new_password,omitempty"`
	}
}

type listUsersRequest struct {
	Q        string `query:"q" doc:"按用户名或显示名搜索"`
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
}

type createUserRequest struct {
	Body struct {
		Username    string `json:"username,omitempty"`
		DisplayName string `json:"display_name,omitempty"`
		Password    string `json:"password,omitempty"`
		Role        string `json:"role,omitempty" doc:"ADMIN / CLERK / VIEWER"`
		Enabled     *bool  `json:"enabled,omitempty"`
		MustChange  *bool  `json:"must_change_password,omitempty"`
	}
}

type updateUserRequest struct {
	ID   string `path:"id"`
	Body struct {
		DisplayName        string `json:"display_name,omitempty"`
		Role               string `json:"role,omitempty"`
		Enabled            *bool  `json:"enabled,omitempty"`
		MustChangePassword *bool  `json:"must_change_password,omitempty"`
	}
}

type resetPasswordRequest struct {
	ID   string `path:"id"`
	Body struct {
		Password string `json:"password,omitempty"`
	}
}

// Register mounts identity routes on the huma API.
func Register(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "auth.login", Method: http.MethodPost, Path: "/api/v1/auth/login",
		Summary: "登录", Tags: []string{"auth"},
	}, func(ctx context.Context, in *loginRequest) (*httpx.Out[LoginResult], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		res, err := svc.Login(ctx, LoginInput{
			Username:   in.Body.Username,
			Password:   in.Body.Password,
			DeviceID:   in.Body.DeviceID,
			DeviceName: in.Body.DeviceName,
			IP:         logging.ClientIPFromContext(ctx),
		})
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*res), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "auth.refresh", Method: http.MethodPost, Path: "/api/v1/auth/refresh",
		Summary: "刷新令牌", Tags: []string{"auth"},
	}, func(ctx context.Context, in *refreshRequest) (*httpx.Out[LoginResult], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		res, err := svc.Refresh(ctx, RefreshInput{
			RefreshToken: in.Body.RefreshToken,
			DeviceID:     in.Body.DeviceID,
			DeviceName:   in.Body.DeviceName,
			IP:           logging.ClientIPFromContext(ctx),
		})
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*res), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "auth.logout", Method: http.MethodPost, Path: "/api/v1/auth/logout",
		Summary: "退出登录", Tags: []string{"auth"},
	}, func(ctx context.Context, in *logoutRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		if err := svc.Logout(ctx, in.Body.RefreshToken); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "me.get", Method: http.MethodGet, Path: "/api/v1/me",
		Summary: "当前用户与权限", Tags: []string{"auth"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Out[MeDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		ac := authx.FromContext(ctx)
		if ac == nil {
			return nil, apperr.Unauthorized("请先登录")
		}
		res, err := svc.Me(ctx, ac.UserID)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*res), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "auth.change-password", Method: http.MethodPost, Path: "/api/v1/auth/change-password",
		Summary: "修改自己的密码", Tags: []string{"auth"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *changePasswordRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		ac := authx.FromContext(ctx)
		if ac == nil {
			return nil, apperr.Unauthorized("请先登录")
		}
		if err := svc.ChangePassword(ctx, ac.UserID, in.Body.OldPassword, in.Body.NewPassword); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "users.list", Method: http.MethodGet, Path: "/api/v1/users",
		Summary: "用户列表", Tags: []string{"users"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermUserManage)},
	}, func(ctx context.Context, in *listUsersRequest) (*httpx.Out[httpx.Page[UserDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		p, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		items, total, err := svc.ListUsers(ctx, in.Q, p.Offset(), p.PageSize)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewPage(items, total, p)), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "users.create", Method: http.MethodPost, Path: "/api/v1/users",
		Summary: "新建用户", Tags: []string{"users"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermUserManage)},
	}, func(ctx context.Context, in *createUserRequest) (*httpx.Out[UserDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		enabled := true
		if in.Body.Enabled != nil {
			enabled = *in.Body.Enabled
		}
		mustChange := true
		if in.Body.MustChange != nil {
			mustChange = *in.Body.MustChange
		}
		res, err := svc.CreateUser(ctx, CreateUserInput{
			Username:           in.Body.Username,
			DisplayName:        in.Body.DisplayName,
			Password:           in.Body.Password,
			Role:               in.Body.Role,
			Enabled:            enabled,
			MustChangePassword: mustChange,
		})
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*res), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "users.update", Method: http.MethodPut, Path: "/api/v1/users/{id}",
		Summary: "更新用户", Tags: []string{"users"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermUserManage)},
	}, func(ctx context.Context, in *updateUserRequest) (*httpx.Out[UserDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		ac := authx.FromContext(ctx)
		enabled := true
		if in.Body.Enabled != nil {
			enabled = *in.Body.Enabled
		}
		res, err := svc.UpdateUser(ctx, ac.UserID, id, UpdateUserInput{
			DisplayName:        in.Body.DisplayName,
			Role:               in.Body.Role,
			Enabled:            enabled,
			MustChangePassword: in.Body.MustChangePassword,
		})
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*res), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "users.reset-password", Method: http.MethodPost, Path: "/api/v1/users/{id}/reset-password",
		Summary: "重置用户密码", Tags: []string{"users"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermUserManage)},
	}, func(ctx context.Context, in *resetPasswordRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.ResetPassword(ctx, id, in.Body.Password); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})
}
