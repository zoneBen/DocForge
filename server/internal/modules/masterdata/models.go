// Package masterdata manages customers, products and the customer+product
// price/remark memory.
package masterdata

import (
	"strconv"
	"time"

	"docforge/server/internal/core/dec"
)

// CustomerDTO is the API representation of a customer.
type CustomerDTO struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	ShortName   string `json:"short_name"`
	Contact     string `json:"contact"`
	Phone       string `json:"phone"`
	Email       string `json:"email"`
	Address     string `json:"address"`
	TaxNo       string `json:"tax_no"`
	BankName    string `json:"bank_name"`
	BankAccount string `json:"bank_account"`
	Remark      string `json:"remark"`
	Enabled     bool   `json:"enabled"`
	DocCount    int64  `json:"doc_count"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// CustomerInput is the create/update payload for a customer.
type CustomerInput struct {
	Code        string `json:"code,omitempty"`
	Name        string `json:"name,omitempty"`
	ShortName   string `json:"short_name,omitempty"`
	Contact     string `json:"contact,omitempty"`
	Phone       string `json:"phone,omitempty"`
	Email       string `json:"email,omitempty"`
	Address     string `json:"address,omitempty"`
	TaxNo       string `json:"tax_no,omitempty"`
	BankName    string `json:"bank_name,omitempty"`
	BankAccount string `json:"bank_account,omitempty"`
	Remark      string `json:"remark,omitempty"`
	Enabled     *bool  `json:"enabled,omitempty"`
}

// CustomerRow is the persisted customer row.
type CustomerRow struct {
	ID          int64
	Code        string
	Name        string
	ShortName   string
	Contact     string
	Phone       string
	Email       string
	Address     string
	TaxNo       string
	BankName    string
	BankAccount string
	Remark      string
	Enabled     bool
	DocCount    int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ToDTO converts a row to its API form.
func (c CustomerRow) ToDTO() CustomerDTO {
	return CustomerDTO{
		ID:          strconv.FormatInt(c.ID, 10),
		Code:        c.Code,
		Name:        c.Name,
		ShortName:   c.ShortName,
		Contact:     c.Contact,
		Phone:       c.Phone,
		Email:       c.Email,
		Address:     c.Address,
		TaxNo:       c.TaxNo,
		BankName:    c.BankName,
		BankAccount: c.BankAccount,
		Remark:      c.Remark,
		Enabled:     c.Enabled,
		DocCount:    c.DocCount,
		CreatedAt:   c.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   c.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// ProductDTO is the API representation of a product.
type ProductDTO struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Spec      string `json:"spec"`
	Unit      string `json:"unit"`
	Barcode   string `json:"barcode"`
	Category  string `json:"category"`
	Remark    string `json:"remark"`
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// ProductInput is the create/update payload for a product.
type ProductInput struct {
	Code     string `json:"code,omitempty"`
	Name     string `json:"name,omitempty"`
	Spec     string `json:"spec,omitempty"`
	Unit     string `json:"unit,omitempty"`
	Barcode  string `json:"barcode,omitempty"`
	Category string `json:"category,omitempty"`
	Remark   string `json:"remark,omitempty"`
	Enabled  *bool  `json:"enabled,omitempty"`
}

// ProductRow is the persisted product row.
type ProductRow struct {
	ID        int64
	Code      string
	Name      string
	Spec      string
	Unit      string
	Barcode   string
	Category  string
	Remark    string
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ToDTO converts a row to its API form.
func (p ProductRow) ToDTO() ProductDTO {
	return ProductDTO{
		ID:        strconv.FormatInt(p.ID, 10),
		Code:      p.Code,
		Name:      p.Name,
		Spec:      p.Spec,
		Unit:      p.Unit,
		Barcode:   p.Barcode,
		Category:  p.Category,
		Remark:    p.Remark,
		Enabled:   p.Enabled,
		CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// PriceMemoryDTO is the API representation of a memory row (joined with names).
type PriceMemoryDTO struct {
	ID            string `json:"id"`
	CustomerID    string `json:"customer_id"`
	CustomerCode  string `json:"customer_code"`
	CustomerName  string `json:"customer_name"`
	ProductID     string `json:"product_id"`
	ProductCode   string `json:"product_code"`
	ProductName   string `json:"product_name"`
	ProductSpec   string `json:"product_spec"`
	ProductUnit   string `json:"product_unit"`
	LastUnitPrice string `json:"last_unit_price"`
	LastRemark    string `json:"last_remark"`
	LastDocID     string `json:"last_doc_id"`
	LastDocNo     string `json:"last_doc_no"`
	LastUsedAt    string `json:"last_used_at"`
	UpdatedByName string `json:"updated_by_name"`
}

// PriceMemoryRow is the persisted memory row.
type PriceMemoryRow struct {
	ID            int64
	CustomerID    int64
	CustomerCode  string
	CustomerName  string
	ProductID     int64
	ProductCode   string
	ProductName   string
	ProductSpec   string
	ProductUnit   string
	LastUnitPrice dec.D
	LastRemark    string
	LastDocID     int64
	LastDocNo     string
	LastUsedAt    time.Time
	UpdatedByName string
}

// ToDTO converts a row to its API form.
func (m PriceMemoryRow) ToDTO() PriceMemoryDTO {
	dto := PriceMemoryDTO{
		ID:            strconv.FormatInt(m.ID, 10),
		CustomerID:    strconv.FormatInt(m.CustomerID, 10),
		CustomerCode:  m.CustomerCode,
		CustomerName:  m.CustomerName,
		ProductID:     strconv.FormatInt(m.ProductID, 10),
		ProductCode:   m.ProductCode,
		ProductName:   m.ProductName,
		ProductSpec:   m.ProductSpec,
		ProductUnit:   m.ProductUnit,
		LastUnitPrice: m.LastUnitPrice.String(),
		LastRemark:    m.LastRemark,
		LastUsedAt:    m.LastUsedAt.UTC().Format(time.RFC3339),
		UpdatedByName: m.UpdatedByName,
	}
	if m.LastDocID > 0 {
		dto.LastDocID = strconv.FormatInt(m.LastDocID, 10)
		dto.LastDocNo = m.LastDocNo
	}
	return dto
}

// MemoryResolve is the single lookup result.
type MemoryResolve struct {
	Found      bool   `json:"found"`
	Price      string `json:"price,omitempty"`
	Remark     string `json:"remark,omitempty"`
	LastUsedAt string `json:"last_used_at,omitempty"`
	LastDocID  string `json:"last_doc_id,omitempty"`
}

// MemoryResolveItem is one batch lookup result.
type MemoryResolveItem struct {
	ProductID  string `json:"product_id"`
	Found      bool   `json:"found"`
	Price      string `json:"price,omitempty"`
	Remark     string `json:"remark,omitempty"`
	LastUsedAt string `json:"last_used_at,omitempty"`
}

// MemoryUpsert is the write performed inside a document save transaction.
type MemoryUpsert struct {
	CustomerID int64
	ProductID  int64
	DocID      int64
	UserID     int64
	UnitPrice  dec.D
	Remark     string
	At         time.Time
}
