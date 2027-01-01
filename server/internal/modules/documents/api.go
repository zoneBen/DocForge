package documents

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

// ---- request types ----

type listDocTypesRequest struct {
	Enabled string `query:"enabled"`
}

type docTypeIDRequest struct {
	ID string `path:"id"`
}

type createDocTypeRequest struct {
	Body DocTypeInput
}

type updateDocTypeRequest struct {
	ID   string `path:"id"`
	Body DocTypeInput
}

type nextNumberPreviewResponse struct {
	DocNo string `json:"doc_no"`
}

type customerDefaultsRequest struct {
	ID         string `path:"id"`
	CustomerID string `path:"customer_id"`
}

type listDocumentsRequest struct {
	DocTypeID  string `query:"doc_type_id"`
	CustomerID string `query:"customer_id"`
	Status     string `query:"status"`
	DateFrom   string `query:"date_from"`
	DateTo     string `query:"date_to"`
	Q          string `query:"q"`
	Page       string `query:"page"`
	PageSize   string `query:"page_size"`
}

type createDocumentRequest struct {
	Body CreateDocumentInput
}

type documentIDRequest struct {
	ID string `path:"id"`
}

type updateDocumentRequest struct {
	ID   string `path:"id"`
	Body UpdateDocumentInput
}

type voidDocumentRequest struct {
	ID   string `path:"id"`
	Body struct {
		Reason string `json:"reason,omitempty"`
	}
}

func parseEnabled(raw string) (*bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return nil, nil
	case "true", "1":
		b := true
		return &b, nil
	case "false", "0":
		b := false
		return &b, nil
	default:
		return nil, apperr.Validation("enabled 参数无效")
	}
}

func parseOptionalID(raw, field string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	id, err := parseID(raw)
	if err != nil {
		return 0, apperr.ValidationField(field, "ID 无效")
	}
	return id, nil
}

// Register mounts document type and document routes.
func Register(api huma.API, svc *Service) {
	// Document types
	huma.Register(api, huma.Operation{
		OperationID: "doc-types.list", Method: http.MethodGet, Path: "/api/v1/doc-types",
		Summary: "单据类型列表", Tags: []string{"doc-types"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocTypeView)},
	}, func(ctx context.Context, in *listDocTypesRequest) (*httpx.Out[[]DocTypeDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		enabled, err := parseEnabled(in.Enabled)
		if err != nil {
			return nil, err
		}
		list, err := svc.ListDocTypes(ctx, enabled)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(list), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "doc-types.create", Method: http.MethodPost, Path: "/api/v1/doc-types",
		Summary: "新建单据类型", Tags: []string{"doc-types"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocTypeWrite)},
	}, func(ctx context.Context, in *createDocTypeRequest) (*httpx.Out[DocTypeDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		dto, err := svc.CreateDocType(ctx, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "doc-types.get", Method: http.MethodGet, Path: "/api/v1/doc-types/{id}",
		Summary: "单据类型详情", Tags: []string{"doc-types"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocTypeView)},
	}, func(ctx context.Context, in *docTypeIDRequest) (*httpx.Out[DocTypeDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		dto, err := svc.GetDocType(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "doc-types.update", Method: http.MethodPut, Path: "/api/v1/doc-types/{id}",
		Summary: "更新单据类型", Tags: []string{"doc-types"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocTypeWrite)},
	}, func(ctx context.Context, in *updateDocTypeRequest) (*httpx.Out[DocTypeDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		dto, err := svc.UpdateDocType(ctx, id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "doc-types.delete", Method: http.MethodDelete, Path: "/api/v1/doc-types/{id}",
		Summary: "删除单据类型", Tags: []string{"doc-types"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocTypeWrite)},
	}, func(ctx context.Context, in *docTypeIDRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		if err := svc.DeleteDocType(ctx, id); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "doc-types.next-number", Method: http.MethodGet, Path: "/api/v1/doc-types/{id}/next-number-preview",
		Summary: "预览下一个单号", Tags: []string{"doc-types"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocTypeView)},
	}, func(ctx context.Context, in *docTypeIDRequest) (*httpx.Out[nextNumberPreviewResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		no, err := svc.PreviewNextNumber(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(nextNumberPreviewResponse{DocNo: no}), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "doc-types.customer-defaults", Method: http.MethodGet, Path: "/api/v1/doc-types/{id}/customers/{customer_id}/defaults",
		Summary: "客户默认模板与条款", Tags: []string{"doc-types"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocView)},
	}, func(ctx context.Context, in *customerDefaultsRequest) (*httpx.Out[DefaultsDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		docTypeID, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		customerID, err := parseID(in.CustomerID)
		if err != nil {
			return nil, apperr.ValidationField("customer_id", "客户 ID 无效")
		}
		dto, err := svc.CustomerDefaults(ctx, docTypeID, customerID)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})

	// Documents
	huma.Register(api, huma.Operation{
		OperationID: "documents.list", Method: http.MethodGet, Path: "/api/v1/documents",
		Summary: "单据列表", Tags: []string{"documents"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocView)},
	}, func(ctx context.Context, in *listDocumentsRequest) (*httpx.Out[httpx.Page[DocumentDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		p, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		docTypeID, err := parseOptionalID(in.DocTypeID, "doc_type_id")
		if err != nil {
			return nil, err
		}
		customerID, err := parseOptionalID(in.CustomerID, "customer_id")
		if err != nil {
			return nil, err
		}
		items, total, err := svc.ListDocuments(ctx, ListFilter{
			DocTypeID:  docTypeID,
			CustomerID: customerID,
			Status:     strings.ToUpper(strings.TrimSpace(in.Status)),
			DateFrom:   strings.TrimSpace(in.DateFrom),
			DateTo:     strings.TrimSpace(in.DateTo),
			Q:          in.Q,
		}, p.Offset(), p.PageSize)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewPage(items, total, p)), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "documents.create", Method: http.MethodPost, Path: "/api/v1/documents",
		Summary: "新建单据草稿", Tags: []string{"documents"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocCreate)},
	}, func(ctx context.Context, in *createDocumentRequest) (*httpx.Out[DocumentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		dto, err := svc.CreateDocument(ctx, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "documents.get", Method: http.MethodGet, Path: "/api/v1/documents/{id}",
		Summary: "单据详情", Tags: []string{"documents"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocView)},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Out[DocumentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		dto, err := svc.GetDocument(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "documents.update", Method: http.MethodPut, Path: "/api/v1/documents/{id}",
		Summary: "保存单据草稿", Tags: []string{"documents"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocEdit)},
	}, func(ctx context.Context, in *updateDocumentRequest) (*httpx.Out[DocumentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		dto, err := svc.UpdateDocument(ctx, id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "documents.delete", Method: http.MethodDelete, Path: "/api/v1/documents/{id}",
		Summary: "删除单据草稿", Tags: []string{"documents"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocEdit)},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		if err := svc.DeleteDocument(ctx, id); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "documents.confirm", Method: http.MethodPost, Path: "/api/v1/documents/{id}/confirm",
		Summary: "确认单据", Tags: []string{"documents"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocConfirm)},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Out[DocumentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		dto, err := svc.ConfirmDocument(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "documents.void", Method: http.MethodPost, Path: "/api/v1/documents/{id}/void",
		Summary: "作废单据", Tags: []string{"documents"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocVoid)},
	}, func(ctx context.Context, in *voidDocumentRequest) (*httpx.Out[DocumentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		dto, err := svc.VoidDocument(ctx, id, in.Body.Reason)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "documents.duplicate", Method: http.MethodPost, Path: "/api/v1/documents/{id}/duplicate",
		Summary: "复制为新草稿", Tags: []string{"documents"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocCreate)},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Out[DocumentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		dto, err := svc.DuplicateDocument(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "documents.archive", Method: http.MethodPost, Path: "/api/v1/documents/{id}/archive",
		Summary: "归档单据 PDF", Tags: []string{"documents"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermDocPrint)},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("documents service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, apperr.ValidationField("id", "ID 无效")
		}
		if err := svc.ArchiveDocument(ctx, id); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})
}
