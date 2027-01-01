package masterdata

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/dec"
	"docforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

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

// ---- request types ----

type listCustomersRequest struct {
	Q        string `query:"q"`
	Enabled  string `query:"enabled"`
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
}

type customerIDRequest struct {
	ID string `path:"id"`
}

type createCustomerRequest struct {
	Body CustomerInput
}

type updateCustomerRequest struct {
	ID   string `path:"id"`
	Body CustomerInput
}

type listProductsRequest struct {
	Q        string `query:"q"`
	Category string `query:"category"`
	Enabled  string `query:"enabled"`
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
}

type productIDRequest struct {
	ID string `path:"id"`
}

type createProductRequest struct {
	Body ProductInput
}

type updateProductRequest struct {
	ID   string `path:"id"`
	Body ProductInput
}

type listMemoryRequest struct {
	CustomerID string `query:"customer_id"`
	ProductID  string `query:"product_id"`
	Q          string `query:"q"`
	Page       string `query:"page"`
	PageSize   string `query:"page_size"`
}

type resolveMemoryRequest struct {
	CustomerID string `query:"customer_id"`
	ProductID  string `query:"product_id"`
}

type resolveBatchRequest struct {
	Body struct {
		CustomerID string   `json:"customer_id"`
		ProductIDs []string `json:"product_ids"`
	}
}

type resolveBatchResponse struct {
	Items []MemoryResolveItem `json:"items"`
}

type updateMemoryRequest struct {
	ID   string `path:"id"`
	Body struct {
		Price  dec.D  `json:"price"`
		Remark string `json:"remark"`
	}
}

type memoryIDRequest struct {
	ID string `path:"id"`
}

type clearMemoryRequest struct {
	CustomerID string `query:"customer_id"`
	ProductID  string `query:"product_id"`
}

type clearMemoryResponse struct {
	OK      bool  `json:"ok"`
	Deleted int64 `json:"deleted"`
}

// Register mounts masterdata routes.
func Register(api huma.API, svc *Service) {
	// Customers
	huma.Register(api, huma.Operation{
		OperationID: "customers.list", Method: http.MethodGet, Path: "/api/v1/customers",
		Summary: "客户列表", Tags: []string{"customers"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCustomerView)},
	}, func(ctx context.Context, in *listCustomersRequest) (*httpx.Out[httpx.Page[CustomerDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		p, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		enabled, err := parseEnabled(in.Enabled)
		if err != nil {
			return nil, err
		}
		items, total, err := svc.ListCustomers(ctx, in.Q, enabled, p.Offset(), p.PageSize)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewPage(items, total, p)), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "customers.create", Method: http.MethodPost, Path: "/api/v1/customers",
		Summary: "新建客户", Tags: []string{"customers"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCustomerEdit)},
	}, func(ctx context.Context, in *createCustomerRequest) (*httpx.Out[CustomerDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		dto, err := svc.CreateCustomer(ctx, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "customers.get", Method: http.MethodGet, Path: "/api/v1/customers/{id}",
		Summary: "客户详情", Tags: []string{"customers"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCustomerView)},
	}, func(ctx context.Context, in *customerIDRequest) (*httpx.Out[CustomerDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		dto, err := svc.GetCustomer(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "customers.update", Method: http.MethodPut, Path: "/api/v1/customers/{id}",
		Summary: "更新客户", Tags: []string{"customers"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCustomerEdit)},
	}, func(ctx context.Context, in *updateCustomerRequest) (*httpx.Out[CustomerDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		dto, err := svc.UpdateCustomer(ctx, id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "customers.delete", Method: http.MethodDelete, Path: "/api/v1/customers/{id}",
		Summary: "删除客户", Tags: []string{"customers"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCustomerEdit)},
	}, func(ctx context.Context, in *customerIDRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteCustomer(ctx, id); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})

	// Products
	huma.Register(api, huma.Operation{
		OperationID: "products.list", Method: http.MethodGet, Path: "/api/v1/products",
		Summary: "商品列表", Tags: []string{"products"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermProductView)},
	}, func(ctx context.Context, in *listProductsRequest) (*httpx.Out[httpx.Page[ProductDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		p, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		enabled, err := parseEnabled(in.Enabled)
		if err != nil {
			return nil, err
		}
		items, total, err := svc.ListProducts(ctx, in.Q, in.Category, enabled, p.Offset(), p.PageSize)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewPage(items, total, p)), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "products.create", Method: http.MethodPost, Path: "/api/v1/products",
		Summary: "新建商品", Tags: []string{"products"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermProductEdit)},
	}, func(ctx context.Context, in *createProductRequest) (*httpx.Out[ProductDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		dto, err := svc.CreateProduct(ctx, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "products.get", Method: http.MethodGet, Path: "/api/v1/products/{id}",
		Summary: "商品详情", Tags: []string{"products"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermProductView)},
	}, func(ctx context.Context, in *productIDRequest) (*httpx.Out[ProductDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		dto, err := svc.GetProduct(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "products.update", Method: http.MethodPut, Path: "/api/v1/products/{id}",
		Summary: "更新商品", Tags: []string{"products"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermProductEdit)},
	}, func(ctx context.Context, in *updateProductRequest) (*httpx.Out[ProductDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		dto, err := svc.UpdateProduct(ctx, id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "products.delete", Method: http.MethodDelete, Path: "/api/v1/products/{id}",
		Summary: "删除商品", Tags: []string{"products"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermProductEdit)},
	}, func(ctx context.Context, in *productIDRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteProduct(ctx, id); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})

	// Price memory
	huma.Register(api, huma.Operation{
		OperationID: "price-memory.list", Method: http.MethodGet, Path: "/api/v1/price-memory",
		Summary: "价格备注记忆列表", Tags: []string{"price-memory"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermPriceMemoView)},
	}, func(ctx context.Context, in *listMemoryRequest) (*httpx.Out[httpx.Page[PriceMemoryDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		p, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		var customerID, productID int64
		if strings.TrimSpace(in.CustomerID) != "" {
			customerID, err = httpx.ParseID(in.CustomerID)
			if err != nil {
				return nil, err
			}
		}
		if strings.TrimSpace(in.ProductID) != "" {
			productID, err = httpx.ParseID(in.ProductID)
			if err != nil {
				return nil, err
			}
		}
		items, total, err := svc.ListMemory(ctx, customerID, productID, in.Q, p.Offset(), p.PageSize)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewPage(items, total, p)), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "price-memory.resolve", Method: http.MethodGet, Path: "/api/v1/price-memory/resolve",
		Summary: "查询单条价格记忆", Tags: []string{"price-memory"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermPriceMemoView)},
	}, func(ctx context.Context, in *resolveMemoryRequest) (*httpx.Out[MemoryResolve], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		customerID, err := httpx.ParseID(in.CustomerID)
		if err != nil {
			return nil, err
		}
		productID, err := httpx.ParseID(in.ProductID)
		if err != nil {
			return nil, err
		}
		res, err := svc.ResolveMemory(ctx, customerID, productID)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*res), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "price-memory.resolve-batch", Method: http.MethodPost, Path: "/api/v1/price-memory/resolve-batch",
		Summary: "批量查询价格记忆", Tags: []string{"price-memory"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermPriceMemoView)},
	}, func(ctx context.Context, in *resolveBatchRequest) (*httpx.Out[resolveBatchResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		customerID, err := httpx.ParseID(in.Body.CustomerID)
		if err != nil {
			return nil, apperr.ValidationField("customer_id", "请选择客户")
		}
		if len(in.Body.ProductIDs) > 500 {
			return nil, apperr.Validation("单次最多查询 500 个商品")
		}
		ids := make([]int64, 0, len(in.Body.ProductIDs))
		for _, raw := range in.Body.ProductIDs {
			id, err := httpx.ParseID(raw)
			if err != nil {
				continue
			}
			ids = append(ids, id)
		}
		items, err := svc.ResolveMemoryBatch(ctx, customerID, ids)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(resolveBatchResponse{Items: items}), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "price-memory.update", Method: http.MethodPut, Path: "/api/v1/price-memory/{id}",
		Summary: "编辑价格记忆", Tags: []string{"price-memory"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermPriceMemoEdit)},
	}, func(ctx context.Context, in *updateMemoryRequest) (*httpx.Out[PriceMemoryDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		dto, err := svc.UpdateMemory(ctx, id, in.Body.Price, in.Body.Remark)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "price-memory.delete", Method: http.MethodDelete, Path: "/api/v1/price-memory/{id}",
		Summary: "删除价格记忆", Tags: []string{"price-memory"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermPriceMemoEdit)},
	}, func(ctx context.Context, in *memoryIDRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteMemory(ctx, id); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "price-memory.clear", Method: http.MethodDelete, Path: "/api/v1/price-memory",
		Summary: "按客户清空价格记忆", Tags: []string{"price-memory"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermPriceMemoEdit)},
	}, func(ctx context.Context, in *clearMemoryRequest) (*httpx.Out[clearMemoryResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		customerID, err := httpx.ParseID(in.CustomerID)
		if err != nil {
			return nil, apperr.ValidationField("customer_id", "缺少客户 ID")
		}
		var productID int64
		if strings.TrimSpace(in.ProductID) != "" {
			productID, err = httpx.ParseID(in.ProductID)
			if err != nil {
				return nil, err
			}
		}
		n, err := svc.ClearMemory(ctx, customerID, productID)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(clearMemoryResponse{OK: true, Deleted: n}), nil
	})
}
