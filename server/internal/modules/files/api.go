package files

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type uploadInput struct {
	RawBody huma.MultipartFormFiles[struct {
		File huma.FormFile `form:"file" required:"true" contentType:"application/octet-stream" doc:"Image file"`
		Kind string        `form:"kind" required:"false" doc:"LOGO / SEAL / SIGNATURE / ASSET"`
	}]
}

// Register mounts file upload (huma) and download (chi) routes.
func Register(api huma.API, router chi.Router, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "files.upload", Method: http.MethodPost, Path: "/api/v1/files",
		Summary: "上传图片资产", Tags: []string{"files"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCompanyManage)},
	}, func(ctx context.Context, in *uploadInput) (*httpx.Out[FileDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		if in.RawBody.Form != nil {
			defer func() { _ = in.RawBody.Form.RemoveAll() }()
		}
		data := in.RawBody.Data()
		if data == nil || !data.File.IsSet {
			return nil, apperr.ValidationField("file", "请选择要上传的文件")
		}
		defer func() { _ = data.File.Close() }()
		dto, err := svc.Upload(ctx, data.Kind, data.File.Filename, data.File.ContentType, data.File)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})

	if router != nil {
		router.Get("/api/v1/files/{id}", authx.Protect("", handleDownload(svc)))
	}
}

func handleDownload(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if svc == nil {
			httpx.WriteError(w, r, apperr.Internal("file service is not configured"))
			return
		}
		id, err := httpx.ParseID(chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		rec, data, err := svc.Read(r.Context(), id)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		disposition := "inline"
		if r.URL.Query().Get("download") == "1" {
			disposition = "attachment"
		}
		w.Header().Set("Content-Type", rec.Mime)
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
		w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`,
			disposition, asciiFallback(rec.FileName), url.PathEscape(rec.FileName)))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}
}

func asciiFallback(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "file"
	}
	return out
}
