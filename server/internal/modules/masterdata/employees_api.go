package masterdata

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/httpx"
)

type listEmployeesRequest struct {
	Q        string `query:"q"`
	Role     string `query:"role"`
	Enabled  string `query:"enabled"`
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
}

type createEmployeeRequest struct {
	Body EmployeeInput
}

type employeeIDRequest struct {
	ID string `path:"id"`
}

type updateEmployeeRequest struct {
	ID   string `path:"id"`
	Body EmployeeInput
}

type listCustomerEmployeesRequest struct {
	ID string `path:"id"`
}

type createCustomerEmployeeRequest struct {
	ID   string `path:"id"`
	Body CustomerEmployeeInput
}

type customerEmployeeIDRequest struct {
	ID string `path:"id"`
}

type updateCustomerEmployeeRequest struct {
	ID   string `path:"id"`
	Body CustomerEmployeeInput
}

type employeeRolesResponse struct {
	Items []string `json:"items"`
}

// RegisterEmployeeRoutes mounts company employee and customer employee routes.
func RegisterEmployeeRoutes(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "employees.roles", Method: http.MethodGet, Path: "/api/v1/employees/roles",
		Summary: "员工角色可选值", Tags: []string{"employees"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermEmployeeView)},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Out[employeeRolesResponse], error) {
		return httpx.Wrap(employeeRolesResponse{Items: EmployeeRoles}), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "employees.list", Method: http.MethodGet, Path: "/api/v1/employees",
		Summary: "员工列表", Tags: []string{"employees"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermEmployeeView)},
	}, func(ctx context.Context, in *listEmployeesRequest) (*httpx.Out[httpx.Page[EmployeeDTO]], error) {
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
		items, total, err := svc.ListEmployees(ctx, in.Q, in.Role, enabled, p.Offset(), p.PageSize)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewPage(items, total, p)), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "employees.create", Method: http.MethodPost, Path: "/api/v1/employees",
		Summary: "新建员工", Tags: []string{"employees"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermEmployeeEdit)},
	}, func(ctx context.Context, in *createEmployeeRequest) (*httpx.Out[EmployeeDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		dto, err := svc.CreateEmployee(ctx, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "employees.get", Method: http.MethodGet, Path: "/api/v1/employees/{id}",
		Summary: "员工详情", Tags: []string{"employees"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermEmployeeView)},
	}, func(ctx context.Context, in *employeeIDRequest) (*httpx.Out[EmployeeDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		dto, err := svc.GetEmployee(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "employees.update", Method: http.MethodPut, Path: "/api/v1/employees/{id}",
		Summary: "更新员工", Tags: []string{"employees"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermEmployeeEdit)},
	}, func(ctx context.Context, in *updateEmployeeRequest) (*httpx.Out[EmployeeDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		dto, err := svc.UpdateEmployee(ctx, id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "employees.delete", Method: http.MethodDelete, Path: "/api/v1/employees/{id}",
		Summary: "删除员工", Tags: []string{"employees"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermEmployeeEdit)},
	}, func(ctx context.Context, in *employeeIDRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteEmployee(ctx, id); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})

	// Customer employees / contacts
	huma.Register(api, huma.Operation{
		OperationID: "customer-employees.list", Method: http.MethodGet, Path: "/api/v1/customers/{id}/employees",
		Summary: "客户联系人列表", Tags: []string{"customers"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCustomerView)},
	}, func(ctx context.Context, in *listCustomerEmployeesRequest) (*httpx.Out[[]CustomerEmployeeDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		list, err := svc.ListCustomerEmployees(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(list), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "customer-employees.create", Method: http.MethodPost, Path: "/api/v1/customers/{id}/employees",
		Summary: "新建客户联系人", Tags: []string{"customers"}, DefaultStatus: http.StatusCreated,
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCustomerEdit)},
	}, func(ctx context.Context, in *createCustomerEmployeeRequest) (*httpx.Out[CustomerEmployeeDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		customerID, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		dto, err := svc.CreateCustomerEmployee(ctx, customerID, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "customer-employees.update", Method: http.MethodPut, Path: "/api/v1/customer-employees/{id}",
		Summary: "更新客户联系人", Tags: []string{"customers"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCustomerEdit)},
	}, func(ctx context.Context, in *updateCustomerEmployeeRequest) (*httpx.Out[CustomerEmployeeDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		dto, err := svc.UpdateCustomerEmployee(ctx, id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.Wrap(*dto), nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "customer-employees.delete", Method: http.MethodDelete, Path: "/api/v1/customer-employees/{id}",
		Summary: "删除客户联系人", Tags: []string{"customers"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermCustomerEdit)},
	}, func(ctx context.Context, in *customerEmployeeIDRequest) (*httpx.Out[httpx.OKResponse], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := httpx.ParseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteCustomerEmployee(ctx, id); err != nil {
			return nil, err
		}
		return httpx.Wrap(*httpx.NewOK()), nil
	})
}
