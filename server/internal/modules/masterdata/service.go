package masterdata

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/audit"
	"docforge/server/internal/core/clock"
	"docforge/server/internal/core/database"
	"docforge/server/internal/core/dec"
)

// Service implements customer, product and price-memory operations.
type Service struct {
	store *Store
	audit *audit.Writer
	now   clock.Clock
}

// NewService builds the masterdata service.
func NewService(store *Store, now clock.Clock, auditWriter *audit.Writer) *Service {
	if now == nil {
		now = clock.System{}
	}
	return &Service{store: store, audit: auditWriter, now: now}
}

func (s *Service) writeAudit(ctx context.Context, action, resource, id string, detail any) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Write(ctx, s.store.db, audit.ActorFrom(ctx), audit.Entry{
		Action: action, Resource: resource, ResourceID: id, Detail: detail,
	})
}

// ---- Customers ----

// ListCustomers returns paged customers with document counts.
func (s *Service) ListCustomers(ctx context.Context, q string, enabled *bool, offset, limit int) ([]CustomerDTO, int64, error) {
	rows, total, err := s.store.ListCustomers(ctx, q, enabled, offset, limit)
	if err != nil {
		return nil, 0, apperr.Internal("查询客户失败").WithCause(err)
	}
	out := make([]CustomerDTO, 0, len(rows))
	for _, r := range rows {
		dto := r.ToDTO()
		if n, err := s.store.CustomerDocCount(ctx, r.ID); err == nil {
			dto.DocCount = n
		}
		out = append(out, dto)
	}
	return out, total, nil
}

// GetCustomer loads one customer.
func (s *Service) GetCustomer(ctx context.Context, id int64) (*CustomerDTO, error) {
	row, err := s.store.GetCustomer(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("客户不存在")
		}
		return nil, apperr.Internal("查询客户失败").WithCause(err)
	}
	dto := row.ToDTO()
	if n, err := s.store.CustomerDocCount(ctx, id); err == nil {
		dto.DocCount = n
	}
	return &dto, nil
}

func validateCustomerInput(in *CustomerInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return apperr.ValidationField("name", "客户名称不能为空")
	}
	trimFields := []struct {
		key, label string
		ptr        *string
		max        int
	}{
		{"code", "客户编码", &in.Code, 64},
		{"name", "客户名称", &in.Name, 128},
		{"short_name", "简称", &in.ShortName, 64},
		{"contact", "联系人", &in.Contact, 64},
		{"phone", "电话", &in.Phone, 64},
		{"email", "邮箱", &in.Email, 128},
		{"address", "地址", &in.Address, 255},
		{"tax_no", "税号", &in.TaxNo, 64},
		{"bank_name", "开户行", &in.BankName, 128},
		{"bank_account", "银行账号", &in.BankAccount, 64},
		{"remark", "备注", &in.Remark, 500},
	}
	for _, f := range trimFields {
		*f.ptr = strings.TrimSpace(*f.ptr)
		if utf8.RuneCountInString(*f.ptr) > f.max {
			return apperr.ValidationField(f.key, f.label+"超过长度限制")
		}
	}
	return nil
}

// CreateCustomer creates a customer (code auto-generated when empty).
func (s *Service) CreateCustomer(ctx context.Context, in CustomerInput) (*CustomerDTO, error) {
	if err := validateCustomerInput(&in); err != nil {
		return nil, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	code := in.Code
	if code == "" {
		next, err := s.store.NextCustomerCode(ctx)
		if err != nil {
			return nil, apperr.Internal("生成客户编码失败").WithCause(err)
		}
		code = next
	} else if exists, err := s.store.CustomerCodeExists(ctx, code, 0); err != nil {
		return nil, apperr.Internal("校验客户编码失败").WithCause(err)
	} else if exists {
		return nil, apperr.Conflict("客户编码已存在").WithField("code", "客户编码已存在")
	}
	id, err := s.store.InsertCustomer(ctx, in, code, enabled)
	if err != nil {
		if errors.Is(err, ErrDuplicate) {
			return nil, apperr.Conflict("客户编码已存在").WithField("code", "客户编码已存在")
		}
		return nil, apperr.Internal("创建客户失败").WithCause(err)
	}
	dto, err := s.GetCustomer(ctx, id)
	if err != nil {
		return nil, err
	}
	s.writeAudit(ctx, audit.ActionCreate, "md_customer", dto.ID, map[string]any{"code": dto.Code, "name": dto.Name})
	return dto, nil
}

// UpdateCustomer updates a customer.
func (s *Service) UpdateCustomer(ctx context.Context, id int64, in CustomerInput) (*CustomerDTO, error) {
	existing, err := s.store.GetCustomer(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("客户不存在")
		}
		return nil, apperr.Internal("查询客户失败").WithCause(err)
	}
	if err := validateCustomerInput(&in); err != nil {
		return nil, err
	}
	enabled := existing.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	code := in.Code
	if code == "" {
		code = existing.Code
	}
	if code != existing.Code {
		if exists, err := s.store.CustomerCodeExists(ctx, code, id); err != nil {
			return nil, apperr.Internal("校验客户编码失败").WithCause(err)
		} else if exists {
			return nil, apperr.Conflict("客户编码已存在").WithField("code", "客户编码已存在")
		}
	}
	if err := s.store.UpdateCustomer(ctx, id, in, code, enabled); err != nil {
		if errors.Is(err, ErrDuplicate) {
			return nil, apperr.Conflict("客户编码已存在").WithField("code", "客户编码已存在")
		}
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("客户不存在")
		}
		return nil, apperr.Internal("更新客户失败").WithCause(err)
	}
	dto, err := s.GetCustomer(ctx, id)
	if err != nil {
		return nil, err
	}
	s.writeAudit(ctx, audit.ActionUpdate, "md_customer", dto.ID, map[string]any{"code": dto.Code, "name": dto.Name, "enabled": dto.Enabled})
	return dto, nil
}

// DeleteCustomer soft-deletes a customer when nothing references it.
func (s *Service) DeleteCustomer(ctx context.Context, id int64) error {
	if _, err := s.store.GetCustomer(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("客户不存在")
		}
		return apperr.Internal("查询客户失败").WithCause(err)
	}
	refs, err := s.store.CustomerRefCount(ctx, id)
	if err != nil {
		return apperr.Internal("校验客户引用失败").WithCause(err)
	}
	if refs > 0 {
		return apperr.Conflict("该客户已被单据、条款、模板或价格记忆引用，只能停用，不能删除")
	}
	if err := s.store.SoftDeleteCustomer(ctx, id); err != nil {
		return apperr.Internal("删除客户失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionDelete, "md_customer", itoa(id), nil)
	return nil
}

// ---- Products ----

// ListProducts returns paged products.
func (s *Service) ListProducts(ctx context.Context, q, category string, enabled *bool, offset, limit int) ([]ProductDTO, int64, error) {
	rows, total, err := s.store.ListProducts(ctx, q, category, enabled, offset, limit)
	if err != nil {
		return nil, 0, apperr.Internal("查询商品失败").WithCause(err)
	}
	out := make([]ProductDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ToDTO())
	}
	return out, total, nil
}

// GetProduct loads one product.
func (s *Service) GetProduct(ctx context.Context, id int64) (*ProductDTO, error) {
	row, err := s.store.GetProduct(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("商品不存在")
		}
		return nil, apperr.Internal("查询商品失败").WithCause(err)
	}
	dto := row.ToDTO()
	return &dto, nil
}

func validateProductInput(in *ProductInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return apperr.ValidationField("name", "商品名称不能为空")
	}
	trimFields := []struct {
		key, label string
		ptr        *string
		max        int
	}{
		{"code", "商品编码", &in.Code, 64},
		{"name", "商品名称", &in.Name, 128},
		{"spec", "规格", &in.Spec, 128},
		{"unit", "单位", &in.Unit, 32},
		{"barcode", "条码", &in.Barcode, 64},
		{"category", "分类", &in.Category, 64},
		{"remark", "备注", &in.Remark, 500},
	}
	for _, f := range trimFields {
		*f.ptr = strings.TrimSpace(*f.ptr)
		if utf8.RuneCountInString(*f.ptr) > f.max {
			return apperr.ValidationField(f.key, f.label+"超过长度限制")
		}
	}
	if in.Unit == "" {
		in.Unit = "件"
	}
	return nil
}

// CreateProduct creates a product.
func (s *Service) CreateProduct(ctx context.Context, in ProductInput) (*ProductDTO, error) {
	if err := validateProductInput(&in); err != nil {
		return nil, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	code := in.Code
	if code == "" {
		next, err := s.store.NextProductCode(ctx)
		if err != nil {
			return nil, apperr.Internal("生成商品编码失败").WithCause(err)
		}
		code = next
	} else if exists, err := s.store.ProductCodeExists(ctx, code, 0); err != nil {
		return nil, apperr.Internal("校验商品编码失败").WithCause(err)
	} else if exists {
		return nil, apperr.Conflict("商品编码已存在").WithField("code", "商品编码已存在")
	}
	id, err := s.store.InsertProduct(ctx, in, code, enabled)
	if err != nil {
		if errors.Is(err, ErrDuplicate) {
			return nil, apperr.Conflict("商品编码已存在").WithField("code", "商品编码已存在")
		}
		return nil, apperr.Internal("创建商品失败").WithCause(err)
	}
	dto, err := s.GetProduct(ctx, id)
	if err != nil {
		return nil, err
	}
	s.writeAudit(ctx, audit.ActionCreate, "md_product", dto.ID, map[string]any{"code": dto.Code, "name": dto.Name})
	return dto, nil
}

// UpdateProduct updates a product.
func (s *Service) UpdateProduct(ctx context.Context, id int64, in ProductInput) (*ProductDTO, error) {
	existing, err := s.store.GetProduct(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("商品不存在")
		}
		return nil, apperr.Internal("查询商品失败").WithCause(err)
	}
	if err := validateProductInput(&in); err != nil {
		return nil, err
	}
	enabled := existing.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	code := in.Code
	if code == "" {
		code = existing.Code
	}
	if code != existing.Code {
		if exists, err := s.store.ProductCodeExists(ctx, code, id); err != nil {
			return nil, apperr.Internal("校验商品编码失败").WithCause(err)
		} else if exists {
			return nil, apperr.Conflict("商品编码已存在").WithField("code", "商品编码已存在")
		}
	}
	if err := s.store.UpdateProduct(ctx, id, in, code, enabled); err != nil {
		if errors.Is(err, ErrDuplicate) {
			return nil, apperr.Conflict("商品编码已存在").WithField("code", "商品编码已存在")
		}
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("商品不存在")
		}
		return nil, apperr.Internal("更新商品失败").WithCause(err)
	}
	dto, err := s.GetProduct(ctx, id)
	if err != nil {
		return nil, err
	}
	s.writeAudit(ctx, audit.ActionUpdate, "md_product", dto.ID, map[string]any{"code": dto.Code, "name": dto.Name, "enabled": dto.Enabled})
	return dto, nil
}

// DeleteProduct soft-deletes a product when nothing references it.
func (s *Service) DeleteProduct(ctx context.Context, id int64) error {
	if _, err := s.store.GetProduct(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("商品不存在")
		}
		return apperr.Internal("查询商品失败").WithCause(err)
	}
	refs, err := s.store.ProductRefCount(ctx, id)
	if err != nil {
		return apperr.Internal("校验商品引用失败").WithCause(err)
	}
	if refs > 0 {
		return apperr.Conflict("该商品已被单据或价格记忆引用，只能停用，不能删除")
	}
	if err := s.store.SoftDeleteProduct(ctx, id); err != nil {
		return apperr.Internal("删除商品失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionDelete, "md_product", itoa(id), nil)
	return nil
}

// ---- Price memory ----

// ListMemory returns paged memory rows.
func (s *Service) ListMemory(ctx context.Context, customerID, productID int64, q string, offset, limit int) ([]PriceMemoryDTO, int64, error) {
	rows, total, err := s.store.ListMemory(ctx, customerID, productID, q, offset, limit)
	if err != nil {
		return nil, 0, apperr.Internal("查询价格记忆失败").WithCause(err)
	}
	out := make([]PriceMemoryDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ToDTO())
	}
	return out, total, nil
}

// ResolveMemory returns the remembered price/remark for (customer, product).
func (s *Service) ResolveMemory(ctx context.Context, customerID, productID int64) (*MemoryResolve, error) {
	row, err := s.store.ResolveMemory(ctx, customerID, productID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return &MemoryResolve{Found: false}, nil
		}
		return nil, apperr.Internal("查询价格记忆失败").WithCause(err)
	}
	return memoryResolveFrom(row), nil
}

func memoryResolveFrom(row *PriceMemoryRow) *MemoryResolve {
	res := &MemoryResolve{
		Found:      true,
		Price:      row.LastUnitPrice.String(),
		Remark:     row.LastRemark,
		LastUsedAt: row.LastUsedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
	if row.LastDocID > 0 {
		res.LastDocID = itoa(row.LastDocID)
	}
	return res
}

// ResolveMemoryBatch resolves many products for one customer.
func (s *Service) ResolveMemoryBatch(ctx context.Context, customerID int64, productIDs []int64) ([]MemoryResolveItem, error) {
	items := make([]MemoryResolveItem, 0, len(productIDs))
	for _, pid := range productIDs {
		row, err := s.store.ResolveMemory(ctx, customerID, pid)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				items = append(items, MemoryResolveItem{ProductID: itoa(pid), Found: false})
				continue
			}
			return nil, apperr.Internal("查询价格记忆失败").WithCause(err)
		}
		items = append(items, MemoryResolveItem{
			ProductID:  itoa(pid),
			Found:      true,
			Price:      row.LastUnitPrice.String(),
			Remark:     row.LastRemark,
			LastUsedAt: row.LastUsedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return items, nil
}

// UpdateMemory manually corrects a memory row.
func (s *Service) UpdateMemory(ctx context.Context, id int64, price dec.D, remark string) (*PriceMemoryDTO, error) {
	if price.IsNegative() {
		return nil, apperr.ValidationField("price", "单价不能为负数")
	}
	if !price.Equal(price.Round(4)) {
		return nil, apperr.ValidationField("price", "单价最多 4 位小数")
	}
	remark = strings.TrimSpace(remark)
	if utf8.RuneCountInString(remark) > 500 {
		return nil, apperr.ValidationField("remark", "备注不能超过 500 个字符")
	}
	if _, err := s.store.GetMemory(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("价格记忆不存在")
		}
		return nil, apperr.Internal("查询价格记忆失败").WithCause(err)
	}
	var userID int64
	if actor := audit.ActorFrom(ctx); actor.UserID > 0 {
		userID = actor.UserID
	}
	if err := s.store.UpdateMemory(ctx, id, price, remark, userID); err != nil {
		return nil, apperr.Internal("更新价格记忆失败").WithCause(err)
	}
	row, err := s.store.GetMemory(ctx, id)
	if err != nil {
		return nil, apperr.Internal("查询价格记忆失败").WithCause(err)
	}
	dto := row.ToDTO()
	s.writeAudit(ctx, audit.ActionUpdate, "md_customer_product_memory", dto.ID, map[string]any{"price": dto.LastUnitPrice, "remark": dto.LastRemark})
	return &dto, nil
}

// DeleteMemory removes one memory row.
func (s *Service) DeleteMemory(ctx context.Context, id int64) error {
	if err := s.store.DeleteMemory(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("价格记忆不存在")
		}
		return apperr.Internal("删除价格记忆失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionDelete, "md_customer_product_memory", itoa(id), nil)
	return nil
}

// ClearMemory removes memory rows for a customer (optionally one product).
func (s *Service) ClearMemory(ctx context.Context, customerID, productID int64) (int64, error) {
	n, err := s.store.ClearMemory(ctx, customerID, productID)
	if err != nil {
		return 0, apperr.Internal("清空价格记忆失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionDelete, "md_customer_product_memory", itoa(customerID),
		map[string]any{"cleared": n, "product_id": productID})
	return n, nil
}

// UpsertMemoryTx writes a memory row inside the caller's transaction.
func (s *Service) UpsertMemoryTx(ctx context.Context, db database.DBTX, up MemoryUpsert) error {
	return s.store.UpsertMemory(ctx, db, up)
}

func itoa(v int64) string {
	return strconv.FormatInt(v, 10)
}
