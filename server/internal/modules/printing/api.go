package printing

import (
	"context"
	"encoding/json"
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

// ---- request types ----

type listTemplatesRequest struct {
	DocTypeID string `query:"doc_type_id"`
	Status    string `query:"status"`
}

type templateIDRequest struct {
	ID string `path:"id"`
}

type createTemplateRequest struct {
	Body TemplateInput
}

type updateTemplateRequest struct {
	ID   string `path:"id"`
	Body TemplateUpdateInput
}

type saveVersionRequest struct {
	ID   string `path:"id"`
	Body struct {
		Model      *TemplateModel `json:"model,omitempty"`
		ChangeNote string         `json:"change_note,omitempty"`
	}
}

type templateVersionRequest struct {
	ID string `path:"id"`
	No string `path:"no"`
}

type variablesRequest struct {
	DocTypeID string `query:"doc_type_id"`
}

type variablesResponse struct {
	Items []variableInfo `json:"items"`
}

type listBindingsRequest struct {
	DocTypeID string `query:"doc_type_id"`
}

type setBindingRequest struct {
	Body TemplateBindingInput
}

type listPrintLogsRequest struct {
	DocumentID string `query:"document_id"`
	Page       string `query:"page"`
	PageSize   string `query:"page_size"`
}

type printLogIDRequest struct {
	ID string `path:"id"`
}

type renderDocumentRequest struct {
	ID   string `path:"id"`
	Body struct {
		TemplateID string `json:"template_id,omitempty"`
		Copies     int    `json:"copies,omitempty"`
	}
}

// Register mounts template / rendering JSON routes and PDF raw routes.
func Register(api huma.API, router chi.Router, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "templates.list", Method: http.MethodGet, Path: "/api/v1/templates",
		Summary: "模板列表", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateView)},
	}, func(ctx context.Context, in *listTemplatesRequest) (*httpx.Out[[]TemplateDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		var docTypeID int64
		if strings.TrimSpace(in.DocTypeID) != "" {
			id, err := parseID64(in.DocTypeID)
			if err != nil {
				return nil, apperr.ValidationField("doc_type_id", "单据类型 ID 无效")
			}
			docTypeID = id
		}
		list, err := svc.ListTemplates(ctx, docTypeID, in.Status)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(list), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "templates.variables", Method: http.MethodGet, Path: "/api/v1/templates/variables",
		Summary: "模板变量清单", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateView)},
	}, func(ctx context.Context, in *variablesRequest) (*httpx.Out[variablesResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		var docTypeID int64
		if strings.TrimSpace(in.DocTypeID) != "" {
			id, err := parseID64(in.DocTypeID)
			if err != nil {
				return nil, apperr.ValidationField("doc_type_id", "单据类型 ID 无效")
			}
			docTypeID = id
		}
		items, err := svc.Variables(ctx, docTypeID)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(variablesResponse{Items: items}), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "templates.create", Method: http.MethodPost, Path: "/api/v1/templates",
		Summary: "新建模板", Tags: []string{"templates"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateWrite)},
	}, func(ctx context.Context, in *createTemplateRequest) (*httpx.Out[TemplateDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		dto, err := svc.CreateTemplate(ctx, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "templates.get", Method: http.MethodGet, Path: "/api/v1/templates/{id}",
		Summary: "模板详情", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateView)},
	}, func(ctx context.Context, in *templateIDRequest) (*httpx.Out[TemplateDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		id, err := parseID64(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "模板 ID 无效")
		}
		dto, err := svc.GetTemplate(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "templates.update", Method: http.MethodPut, Path: "/api/v1/templates/{id}",
		Summary: "更新模板", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateWrite)},
	}, func(ctx context.Context, in *updateTemplateRequest) (*httpx.Out[TemplateDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		id, err := parseID64(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "模板 ID 无效")
		}
		dto, err := svc.UpdateTemplate(ctx, id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "templates.delete", Method: http.MethodDelete, Path: "/api/v1/templates/{id}",
		Summary: "删除模板", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateWrite)},
	}, func(ctx context.Context, in *templateIDRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		id, err := parseID64(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "模板 ID 无效")
		}
		if err := svc.DeleteTemplate(ctx, id); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "templates.versions.create", Method: http.MethodPost, Path: "/api/v1/templates/{id}/versions",
		Summary: "保存模板新版本", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateWrite)},
	}, func(ctx context.Context, in *saveVersionRequest) (*httpx.Out[TemplateDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		id, err := parseID64(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "模板 ID 无效")
		}
		if in.Body.Model == nil {
			return nil, apperr.ValidationField("model", "模板模型不能为空")
		}
		dto, err := svc.SaveVersion(ctx, id, *in.Body.Model, in.Body.ChangeNote)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "templates.activate", Method: http.MethodPost, Path: "/api/v1/templates/{id}/activate",
		Summary: "发布模板", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateWrite)},
	}, func(ctx context.Context, in *templateIDRequest) (*httpx.Out[TemplateDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		id, err := parseID64(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "模板 ID 无效")
		}
		dto, err := svc.ActivateTemplate(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "templates.versions.list", Method: http.MethodGet, Path: "/api/v1/templates/{id}/versions",
		Summary: "模板版本列表", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateView)},
	}, func(ctx context.Context, in *templateIDRequest) (*httpx.Out[[]TemplateVersionDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		id, err := parseID64(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "模板 ID 无效")
		}
		list, err := svc.ListVersions(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(list), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "templates.versions.get", Method: http.MethodGet, Path: "/api/v1/templates/{id}/versions/{no}",
		Summary: "模板版本详情", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateView)},
	}, func(ctx context.Context, in *templateVersionRequest) (*httpx.Out[TemplateVersionDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		id, err := parseID64(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "模板 ID 无效")
		}
		no := 0
		if _, err := fmt.Sscanf(strings.TrimSpace(in.No), "%d", &no); err != nil || no <= 0 {
			return nil, apperr.ValidationField("no", "版本号无效")
		}
		dto, err := svc.GetVersion(ctx, id, no)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "templates.versions.restore", Method: http.MethodPost, Path: "/api/v1/templates/{id}/versions/{no}/restore",
		Summary: "回滚到历史版本", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateWrite)},
	}, func(ctx context.Context, in *templateVersionRequest) (*httpx.Out[TemplateDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		id, err := parseID64(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "模板 ID 无效")
		}
		no := 0
		if _, err := fmt.Sscanf(strings.TrimSpace(in.No), "%d", &no); err != nil || no <= 0 {
			return nil, apperr.ValidationField("no", "版本号无效")
		}
		dto, err := svc.RestoreVersion(ctx, id, no)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "template-bindings.list", Method: http.MethodGet, Path: "/api/v1/template-bindings",
		Summary: "模板绑定列表", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateView)},
	}, func(ctx context.Context, in *listBindingsRequest) (*httpx.Out[[]TemplateBindingDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		var docTypeID int64
		if strings.TrimSpace(in.DocTypeID) != "" {
			id, err := parseID64(in.DocTypeID)
			if err != nil {
				return nil, apperr.ValidationField("doc_type_id", "单据类型 ID 无效")
			}
			docTypeID = id
		}
		list, err := svc.ListBindings(ctx, docTypeID)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(list), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "template-bindings.set", Method: http.MethodPut, Path: "/api/v1/template-bindings",
		Summary: "保存模板绑定", Tags: []string{"templates"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermTemplateWrite)},
	}, func(ctx context.Context, in *setBindingRequest) (*httpx.Out[[]TemplateBindingDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		list, err := svc.SetBinding(ctx, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(list), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.render", Method: http.MethodPost, Path: "/api/v1/documents/{id}/render",
		Summary: "渲染单据 PDF", Tags: []string{"documents"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocPrint)},
	}, func(ctx context.Context, in *renderDocumentRequest) (*httpx.Out[RenderResult], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		id, err := parseID64(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "单据 ID 无效")
		}
		var templateID int64
		if strings.TrimSpace(in.Body.TemplateID) != "" {
			tid, err := parseID64(in.Body.TemplateID)
			if err != nil {
				return nil, apperr.ValidationField("template_id", "模板 ID 无效")
			}
			templateID = tid
		}
		res, err := svc.RenderDocument(ctx, id, templateID, in.Body.Copies)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*res), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print-logs.list", Method: http.MethodGet, Path: "/api/v1/print-logs",
		Summary: "打印记录列表", Tags: []string{"printing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermPrintLogView)},
	}, func(ctx context.Context, in *listPrintLogsRequest) (*httpx.Out[httpx.Page[PrintLogDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		p, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		var documentID int64
		if strings.TrimSpace(in.DocumentID) != "" {
			id, err := parseID64(in.DocumentID)
			if err != nil {
				return nil, apperr.ValidationField("document_id", "单据 ID 无效")
			}
			documentID = id
		}
		items, total, err := svc.ListPrintLogs(ctx, documentID, p.Offset(), p.PageSize)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewPage(items, total, p)), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "print-logs.get", Method: http.MethodGet, Path: "/api/v1/print-logs/{id}",
		Summary: "打印记录详情", Tags: []string{"printing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermPrintLogView)},
	}, func(ctx context.Context, in *printLogIDRequest) (*httpx.Out[PrintLogDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("printing service is not configured")
		}
		id, err := parseID64(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "记录 ID 无效")
		}
		dto, err := svc.GetPrintLog(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})

	if router == nil {
		return
	}
	// Raw PDF endpoints.
	router.Post("/api/v1/templates/{id}/preview", authx.Protect(authx.PermTemplateView, svc.handlePreview))
	router.Get("/api/v1/documents/{id}/pdf", authx.Protect(authx.PermDocPrint, svc.handleDocumentPDF))
	router.Get("/api/v1/print-logs/{id}/file", authx.Protect(authx.PermPrintLogView, svc.handlePrintLogFile))
}

func writePDF(w http.ResponseWriter, data []byte, fileName string) {
	ascii := asciiFileName(fileName)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"; filename*=UTF-8''%s`, ascii, url.PathEscape(fileName)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func asciiFileName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			b.WriteByte('_')
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if out == "" || out == ".pdf" {
		return "document.pdf"
	}
	if !strings.HasSuffix(strings.ToLower(out), ".pdf") {
		out += ".pdf"
	}
	return out
}

func (s *Service) handlePreview(w http.ResponseWriter, r *http.Request) {
	if s == nil {
		httpx.WriteError(w, r, apperr.Internal("printing service is not configured"))
		return
	}
	id, err := parseID64(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, apperr.ValidationField("id", "模板 ID 无效"))
		return
	}
	var body struct {
		Sample     string `json:"sample"`
		DocumentID string `json:"document_id"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body)
	}
	var documentID int64
	if strings.TrimSpace(body.DocumentID) != "" {
		did, derr := parseID64(body.DocumentID)
		if derr != nil {
			httpx.WriteError(w, r, apperr.ValidationField("document_id", "单据 ID 无效"))
			return
		}
		if !authx.Can(r.Context(), authx.PermDocView) {
			httpx.WriteError(w, r, apperr.Forbidden("没有权限查看单据"))
			return
		}
		documentID = did
	}
	sample := strings.TrimSpace(body.Sample)
	if documentID == 0 && strings.EqualFold(sample, "DOCUMENT") {
		httpx.WriteError(w, r, apperr.ValidationField("document_id", "选择单据预览时必须提供 document_id"))
		return
	}
	pdf, name, err := s.Preview(r.Context(), id, sample, documentID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	writePDF(w, pdf, name)
}

func (s *Service) handleDocumentPDF(w http.ResponseWriter, r *http.Request) {
	if s == nil {
		httpx.WriteError(w, r, apperr.Internal("printing service is not configured"))
		return
	}
	id, err := parseID64(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, apperr.ValidationField("id", "单据 ID 无效"))
		return
	}
	var templateID int64
	if raw := strings.TrimSpace(r.URL.Query().Get("template_id")); raw != "" {
		tid, terr := parseID64(raw)
		if terr != nil {
			httpx.WriteError(w, r, apperr.ValidationField("template_id", "模板 ID 无效"))
			return
		}
		templateID = tid
	}
	pdf, name, err := s.GetDocumentPDF(r.Context(), id, templateID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	writePDF(w, pdf, name)
}

func (s *Service) handlePrintLogFile(w http.ResponseWriter, r *http.Request) {
	if s == nil {
		httpx.WriteError(w, r, apperr.Internal("printing service is not configured"))
		return
	}
	id, err := parseID64(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, apperr.ValidationField("id", "记录 ID 无效"))
		return
	}
	data, name, err := s.ReadPrintLogFile(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	writePDF(w, data, name)
}
