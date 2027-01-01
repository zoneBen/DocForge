package clauses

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

type listClausesRequest struct {
	Q        string `query:"q"`
	Category string `query:"category"`
	Enabled  string `query:"enabled"`
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
}

type clauseIDRequest struct {
	ID string `path:"id"`
}

type createClauseRequest struct {
	Body ClauseInput
}

type updateClauseRequest struct {
	ID   string `path:"id"`
	Body ClauseInput
}

type getBindingRequest struct {
	DocTypeID  string `query:"doc_type_id"`
	CustomerID string `query:"customer_id"`
}

type setBindingRequest struct {
	Body struct {
		DocTypeID  string   `json:"doc_type_id,omitempty"`
		CustomerID string   `json:"customer_id,omitempty"`
		ClauseIDs  []string `json:"clause_ids,omitempty"`
	}
}

type copyDefaultRequest struct {
	Body struct {
		DocTypeID  string `json:"doc_type_id,omitempty"`
		CustomerID string `json:"customer_id,omitempty"`
	}
}

type categoriesResponse struct {
	Categories []string `json:"categories"`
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

// Register mounts clause routes.
func Register(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "clauses.list", Method: http.MethodGet, Path: "/api/v1/clauses",
		Summary: "条款列表", Tags: []string{"clauses"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermClauseView)},
	}, func(ctx context.Context, in *listClausesRequest) (*httpx.Out[httpx.Page[ClauseDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("clause service is not configured")
		}
		p, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		enabled, err := parseEnabled(in.Enabled)
		if err != nil {
			return nil, err
		}
		items, total, err := svc.ListClauses(ctx, in.Q, in.Category, enabled, p.Offset(), p.PageSize)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewPage(items, total, p)), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "clauses.categories", Method: http.MethodGet, Path: "/api/v1/clauses/categories",
		Summary: "条款分类列表", Tags: []string{"clauses"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermClauseView)},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Out[categoriesResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("clause service is not configured")
		}
		list, err := svc.Categories(ctx)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(categoriesResponse{Categories: list}), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "clauses.create", Method: http.MethodPost, Path: "/api/v1/clauses",
		Summary: "新建条款", Tags: []string{"clauses"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermClauseWrite)},
	}, func(ctx context.Context, in *createClauseRequest) (*httpx.Out[ClauseDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("clause service is not configured")
		}
		dto, err := svc.CreateClause(ctx, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "clauses.get", Method: http.MethodGet, Path: "/api/v1/clauses/{id}",
		Summary: "条款详情", Tags: []string{"clauses"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermClauseView)},
	}, func(ctx context.Context, in *clauseIDRequest) (*httpx.Out[ClauseDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("clause service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		dto, err := svc.GetClause(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "clauses.update", Method: http.MethodPut, Path: "/api/v1/clauses/{id}",
		Summary: "更新条款", Tags: []string{"clauses"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermClauseWrite)},
	}, func(ctx context.Context, in *updateClauseRequest) (*httpx.Out[ClauseDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("clause service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		dto, err := svc.UpdateClause(ctx, id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "clauses.delete", Method: http.MethodDelete, Path: "/api/v1/clauses/{id}",
		Summary: "删除条款", Tags: []string{"clauses"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermClauseWrite)},
	}, func(ctx context.Context, in *clauseIDRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("clause service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteClause(ctx, id); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "clause-bindings.get", Method: http.MethodGet, Path: "/api/v1/clause-bindings",
		Summary: "读取条款绑定", Tags: []string{"clauses"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermClauseView)},
	}, func(ctx context.Context, in *getBindingRequest) (*httpx.Out[BindingDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("clause service is not configured")
		}
		docTypeID, err := httpx.ParseID(in.DocTypeID)
		if err != nil {
			return nil, apperr.ValidationField("doc_type_id", "请选择单据类型")
		}
		var customerID *int64
		if strings.TrimSpace(in.CustomerID) != "" {
			cid, err := httpx.ParseID(in.CustomerID)
			if err != nil {
				return nil, apperr.ValidationField("customer_id", "客户 ID 无效")
			}
			customerID = &cid
		}
		dto, err := svc.GetBinding(ctx, docTypeID, customerID)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "clause-bindings.replace", Method: http.MethodPut, Path: "/api/v1/clause-bindings",
		Summary: "保存条款绑定", Tags: []string{"clauses"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermClauseWrite)},
	}, func(ctx context.Context, in *setBindingRequest) (*httpx.Out[BindingDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("clause service is not configured")
		}
		docTypeID, err := httpx.ParseID(in.Body.DocTypeID)
		if err != nil {
			return nil, apperr.ValidationField("doc_type_id", "请选择单据类型")
		}
		var customerID *int64
		if strings.TrimSpace(in.Body.CustomerID) != "" {
			cid, err := httpx.ParseID(in.Body.CustomerID)
			if err != nil {
				return nil, apperr.ValidationField("customer_id", "客户 ID 无效")
			}
			customerID = &cid
		}
		dto, err := svc.SetBinding(ctx, docTypeID, customerID, in.Body.ClauseIDs)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "clause-bindings.copy-default", Method: http.MethodPost, Path: "/api/v1/clause-bindings/copy-default",
		Summary: "从默认条款复制到该客户", Tags: []string{"clauses"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermClauseWrite)},
	}, func(ctx context.Context, in *copyDefaultRequest) (*httpx.Out[BindingDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("clause service is not configured")
		}
		docTypeID, err := httpx.ParseID(in.Body.DocTypeID)
		if err != nil {
			return nil, apperr.ValidationField("doc_type_id", "请选择单据类型")
		}
		customerID, err := httpx.ParseID(in.Body.CustomerID)
		if err != nil {
			return nil, apperr.ValidationField("customer_id", "请选择客户")
		}
		dto, err := svc.CopyDefault(ctx, docTypeID, customerID)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
}
