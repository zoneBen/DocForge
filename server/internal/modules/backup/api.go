package backup

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type restoreRequest struct {
	Name string `path:"name"`
	Body struct {
		Confirm string `json:"confirm,omitempty"`
	}
}

type restoreResponse struct {
	OK       bool     `json:"ok"`
	Restored []string `json:"restored"`
	Message  string   `json:"message"`
}

// Register mounts backup JSON routes and the raw download route.
func Register(api huma.API, router chi.Router, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "backups.list", Method: http.MethodGet, Path: "/api/v1/backups",
		Summary: "备份列表", Tags: []string{"system"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermBackupManage)},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Out[[]Info], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		items, err := svc.List()
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(items), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "backups.create", Method: http.MethodPost, Path: "/api/v1/backups",
		Summary: "立即备份", Tags: []string{"system"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermBackupManage)},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Out[Info], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		info, err := svc.Create(ctx)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*info), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "backups.restore", Method: http.MethodPost, Path: "/api/v1/backups/{name}/restore",
		Summary: "还原备份", Tags: []string{"system"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermBackupManage)},
	}, func(ctx context.Context, in *restoreRequest) (*httpx.Out[restoreResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		if !strings.EqualFold(strings.TrimSpace(in.Body.Confirm), "RESTORE") {
			return nil, apperr.ValidationField("confirm", "请输入 RESTORE 确认还原")
		}
		if err := svc.Restore(ctx, in.Name); err != nil {
			return nil, err
		}
		return httpx.Wrap(restoreResponse{OK: true, Restored: []string{"DB", "FILES"}, Message: "备份已还原"}), nil
	})

	if router != nil {
		router.Get("/api/v1/backups/{name}/download", authx.Protect(authx.PermBackupManage, func(w http.ResponseWriter, r *http.Request) {
			if svc == nil {
				httpx.WriteError(w, r, apperr.Internal("backup service is not configured"))
				return
			}
			name := chi.URLParam(r, "name")
			path, err := svc.ArchivePath(name)
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			data, err := os.ReadFile(path)
			if err != nil {
				httpx.WriteError(w, r, apperr.NotFound("备份文件不存在"))
				return
			}
			w.Header().Set("Content-Type", "application/zip")
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, name, url.PathEscape(name)))
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "private, no-store")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		}))
	}
}
