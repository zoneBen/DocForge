// Package documents manages document types, numbering, documents, their
// lines, clause snapshots and the draft → confirmed → void state machine.
package documents

import (
	"strconv"
	"strings"
	"time"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/dec"
	"docforge/server/internal/modules/masterdata"
)

// Document statuses.
const (
	StatusDraft     = "DRAFT"
	StatusConfirmed = "CONFIRMED"
	StatusVoid      = "VOID"
)

// NumberRule describes how document numbers are generated.
type NumberRule struct {
	Prefix     string `json:"prefix"`
	DateFormat string `json:"date_format"`
	Width      int    `json:"width"`
	Reset      string `json:"reset"`
}

// CustomFieldDef defines one per-doc-type custom header field.
type CustomFieldDef struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"` // text / textarea / number / date / select / checkbox
	Required bool     `json:"required,omitempty"`
	Default  string   `json:"default,omitempty"`
	Options  []string `json:"options,omitempty"`
}

// InfoSchema describes which information blocks and fields a document type
// collects on the document form and exposes to print templates. It is the
// single source of truth for the unified "create -> choose information ->
// template design" workflow.
type InfoSchema struct {
	// CustomerFields is a subset of CustomerFieldOptions keys.
	CustomerFields []string `json:"customer_fields"`
	// Employee enables choosing one of our company employees (md_employee).
	Employee bool `json:"employee"`
	// CustomerEmployee enables choosing one contact/employee of the customer.
	CustomerEmployee bool `json:"customer_employee"`
	// Items enables product lines; ItemColumns is a subset of ItemColumnOptions keys.
	Items       bool     `json:"items"`
	ItemColumns []string `json:"item_columns"`
	Clauses     bool     `json:"clauses"`
	Remark      bool     `json:"remark"`
}

// FieldOption is a selectable information field key + label.
type FieldOption struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// CustomerFieldOptions lists the customer information fields a document type can collect.
var CustomerFieldOptions = []FieldOption{
	{Key: "name", Label: "客户名称"},
	{Key: "short_name", Label: "客户简称"},
	{Key: "code", Label: "客户编码"},
	{Key: "contact", Label: "联系人"},
	{Key: "phone", Label: "联系电话"},
	{Key: "email", Label: "邮箱"},
	{Key: "address", Label: "地址"},
	{Key: "tax_no", Label: "税号"},
	{Key: "bank_name", Label: "开户行"},
	{Key: "bank_account", Label: "银行账号"},
}

// ItemColumnOptions lists the product line columns a document type can collect.
var ItemColumnOptions = []FieldOption{
	{Key: "line_no", Label: "序号"},
	{Key: "product_code", Label: "商品编码"},
	{Key: "product_name", Label: "商品名称"},
	{Key: "spec", Label: "规格"},
	{Key: "unit_name", Label: "单位"},
	{Key: "quantity", Label: "数量"},
	{Key: "unit_price", Label: "单价"},
	{Key: "amount", Label: "金额"},
	{Key: "remark", Label: "备注"},
}

// DefaultInfoSchema returns the full schema used by builtin types and legacy rows.
func DefaultInfoSchema() InfoSchema {
	customer := make([]string, 0, len(CustomerFieldOptions))
	for _, o := range CustomerFieldOptions {
		customer = append(customer, o.Key)
	}
	cols := make([]string, 0, len(ItemColumnOptions))
	for _, o := range ItemColumnOptions {
		cols = append(cols, o.Key)
	}
	return InfoSchema{
		CustomerFields: customer, Employee: true, CustomerEmployee: true,
		Items: true, ItemColumns: cols, Clauses: true, Remark: true,
	}
}

// normalizeInfoSchema validates the schema and orders keys canonically.
func normalizeInfoSchema(in InfoSchema) (InfoSchema, error) {
	allowedCustomer := map[string]bool{}
	for _, o := range CustomerFieldOptions {
		allowedCustomer[o.Key] = true
	}
	seen := map[string]bool{}
	out := InfoSchema{Employee: in.Employee, CustomerEmployee: in.CustomerEmployee, Items: in.Items, Clauses: in.Clauses, Remark: in.Remark}
	for _, key := range in.CustomerFields {
		key = strings.TrimSpace(key)
		if !allowedCustomer[key] {
			return out, apperr.ValidationField("schema.customer_fields", "未知的客户信息字段："+key)
		}
		seen[key] = true
	}
	for _, o := range CustomerFieldOptions {
		if seen[o.Key] {
			out.CustomerFields = append(out.CustomerFields, o.Key)
		}
	}
	allowedCol := map[string]bool{}
	for _, o := range ItemColumnOptions {
		allowedCol[o.Key] = true
	}
	colSeen := map[string]bool{}
	for _, key := range in.ItemColumns {
		key = strings.TrimSpace(key)
		if !allowedCol[key] {
			return out, apperr.ValidationField("schema.item_columns", "未知的明细列："+key)
		}
		colSeen[key] = true
	}
	for _, o := range ItemColumnOptions {
		if colSeen[o.Key] {
			out.ItemColumns = append(out.ItemColumns, o.Key)
		}
	}
	if out.Items && len(out.ItemColumns) == 0 {
		return out, apperr.ValidationField("schema.item_columns", "启用商品明细时至少选择一列")
	}
	if !out.Items {
		out.ItemColumns = nil
	}
	return out, nil
}

// DocTypeDTO is the API representation of a document type.
type DocTypeDTO struct {
	ID           string           `json:"id"`
	Code         string           `json:"code"`
	Name         string           `json:"name"`
	Builtin      bool             `json:"builtin"`
	Enabled      bool             `json:"enabled"`
	NumberRule   NumberRule       `json:"number_rule"`
	CustomFields []CustomFieldDef `json:"custom_fields"`
	Schema       InfoSchema       `json:"schema"`
	SortNo       int              `json:"sort_no"`
	CreatedAt    string           `json:"created_at"`
	UpdatedAt    string           `json:"updated_at"`
}

// DocTypeInput is the create/update payload for a document type.
type DocTypeInput struct {
	Code         string           `json:"code,omitempty"`
	Name         string           `json:"name,omitempty"`
	Enabled      *bool            `json:"enabled,omitempty"`
	NumberRule   *NumberRule      `json:"number_rule,omitempty"`
	CustomFields []CustomFieldDef `json:"custom_fields,omitempty"`
	Schema       *InfoSchema      `json:"schema,omitempty"`
	SortNo       *int             `json:"sort_no,omitempty"`
}

// DocumentLineInput is one input line. LineNo and Amount are accepted for
// round-tripping DTOs but recomputed by the server.
type DocumentLineInput struct {
	LineNo      int    `json:"line_no,omitempty"`
	ProductID   string `json:"product_id,omitempty"`
	ProductCode string `json:"product_code,omitempty"`
	ProductName string `json:"product_name,omitempty"`
	Spec        string `json:"spec,omitempty"`
	UnitName    string `json:"unit_name,omitempty"`
	Quantity    dec.D  `json:"quantity,omitempty"`
	UnitPrice   dec.D  `json:"unit_price,omitempty"`
	Amount      dec.D  `json:"amount,omitempty"`
	Remark      string `json:"remark,omitempty"`
}

// DocumentClauseInput is one clause snapshot input. SeqNo is accepted for
// round-tripping DTOs but recomputed by the server.
type DocumentClauseInput struct {
	ClauseID string `json:"clause_id,omitempty"`
	SeqNo    int    `json:"seq_no,omitempty"`
	Title    string `json:"title,omitempty"`
	Content  string `json:"content,omitempty"`
}

// CreateDocumentInput is the body for POST /documents.
type CreateDocumentInput struct {
	DocTypeID          string                `json:"doc_type_id,omitempty"`
	CustomerID         string                `json:"customer_id,omitempty"`
	EmployeeID         string                `json:"employee_id,omitempty"`
	CustomerEmployeeID string                `json:"customer_employee_id,omitempty"`
	Title              string                `json:"title,omitempty"`
	DocDate            string                `json:"doc_date,omitempty"`
	TemplateID         string                `json:"template_id,omitempty"`
	Remark             string                `json:"remark,omitempty"`
	CustomFields       map[string]string     `json:"custom_fields,omitempty"`
	Lines              []DocumentLineInput   `json:"lines,omitempty"`
	Clauses            []DocumentClauseInput `json:"clauses,omitempty"`
}

// UpdateDocumentInput is the body for PUT /documents/{id}. Nil slices/maps keep
// the existing value; nil EmployeeID/CustomerEmployeeID keep the existing selection.
type UpdateDocumentInput struct {
	Title              string                `json:"title,omitempty"`
	DocDate            string                `json:"doc_date,omitempty"`
	CustomerID         string                `json:"customer_id,omitempty"`
	EmployeeID         *string               `json:"employee_id,omitempty"`
	CustomerEmployeeID *string               `json:"customer_employee_id,omitempty"`
	TemplateID         string                `json:"template_id,omitempty"`
	Remark             string                `json:"remark,omitempty"`
	CustomFields       map[string]string     `json:"custom_fields,omitempty"`
	Lines              []DocumentLineInput   `json:"lines,omitempty"`
	Clauses            []DocumentClauseInput `json:"clauses,omitempty"`
	RowVersion         int                   `json:"row_version,omitempty"`
}

// DocumentLineDTO is the API representation of a document line.
type DocumentLineDTO struct {
	LineNo      int    `json:"line_no"`
	ProductID   string `json:"product_id,omitempty"`
	ProductCode string `json:"product_code"`
	ProductName string `json:"product_name"`
	Spec        string `json:"spec"`
	UnitName    string `json:"unit_name"`
	Quantity    string `json:"quantity"`
	UnitPrice   string `json:"unit_price"`
	Amount      string `json:"amount"`
	Remark      string `json:"remark"`
}

// DocumentClauseDTO is the API representation of a clause snapshot.
type DocumentClauseDTO struct {
	ClauseID string `json:"clause_id,omitempty"`
	SeqNo    int    `json:"seq_no"`
	Title    string `json:"title"`
	Content  string `json:"content"`
}

// DocumentDTO is the API representation of a document.
type DocumentDTO struct {
	ID                  string              `json:"id"`
	DocNo               string              `json:"doc_no"`
	DocTypeID           string              `json:"doc_type_id"`
	DocTypeCode         string              `json:"doc_type_code"`
	DocTypeName         string              `json:"doc_type_name"`
	CustomerID          string              `json:"customer_id"`
	TemplateID          string              `json:"template_id"`
	TemplateVersion     int                 `json:"template_version"`
	Status              string              `json:"status"`
	Title               string              `json:"title"`
	DocDate             string              `json:"doc_date"`
	CustomerCode        string              `json:"customer_code"`
	CustomerName        string              `json:"customer_name"`
	CustomerShortName   string              `json:"customer_short_name"`
	CustomerContact     string              `json:"customer_contact"`
	CustomerPhone       string              `json:"customer_phone"`
	CustomerEmail       string              `json:"customer_email"`
	CustomerAddress     string              `json:"customer_address"`
	CustomerTaxNo       string              `json:"customer_tax_no"`
	CustomerBankName    string              `json:"customer_bank_name"`
	CustomerBankAccount string              `json:"customer_bank_account"`
	CustomerContactRole string              `json:"customer_contact_role"`
	CustomerEmployeeID  string              `json:"customer_employee_id"`
	EmployeeID          string              `json:"employee_id"`
	EmployeeName        string              `json:"employee_name"`
	EmployeeRole        string              `json:"employee_role"`
	EmployeePhone       string              `json:"employee_phone"`
	TotalQty            string              `json:"total_qty"`
	TotalAmount         string              `json:"total_amount"`
	TotalAmountCn       string              `json:"total_amount_cn"`
	Remark              string              `json:"remark"`
	CustomFields        map[string]string   `json:"custom_fields"`
	Lines               []DocumentLineDTO   `json:"lines,omitempty"`
	Clauses             []DocumentClauseDTO `json:"clauses,omitempty"`
	ConfirmedAt         string              `json:"confirmed_at,omitempty"`
	ConfirmedBy         string              `json:"confirmed_by,omitempty"`
	ConfirmedByName     string              `json:"confirmed_by_name,omitempty"`
	VoidedAt            string              `json:"voided_at,omitempty"`
	VoidedBy            string              `json:"voided_by,omitempty"`
	VoidedByName        string              `json:"voided_by_name,omitempty"`
	VoidReason          string              `json:"void_reason,omitempty"`
	CreatedBy           string              `json:"created_by,omitempty"`
	CreatedByName       string              `json:"created_by_name,omitempty"`
	CreatedAt           string              `json:"created_at"`
	UpdatedAt           string              `json:"updated_at"`
	RowVersion          int                 `json:"row_version"`
	Editable            bool                `json:"editable"`
}

// DocumentRow is the persisted document header.
type DocumentRow struct {
	ID                  int64
	DocNo               string
	DocTypeID           int64
	DocTypeCode         string
	DocTypeName         string
	CustomerID          int64
	TemplateID          int64
	TemplateVersion     int
	Status              string
	Title               string
	DocDate             time.Time
	CustomerCode        string
	CustomerName        string
	CustomerShortName   string
	CustomerContact     string
	CustomerPhone       string
	CustomerEmail       string
	CustomerAddress     string
	CustomerTaxNo       string
	CustomerBankName    string
	CustomerBankAccount string
	CustomerContactRole string
	CustomerEmployeeID  int64
	EmployeeID          int64
	EmployeeName        string
	EmployeeRole        string
	EmployeePhone       string
	TotalQty            dec.D
	TotalAmount         dec.D
	Remark              string
	CustomFields        map[string]string
	ConfirmedAt         *time.Time
	ConfirmedBy         int64
	ConfirmedByName     string
	VoidedAt            *time.Time
	VoidedBy            int64
	VoidedByName        string
	VoidReason          string
	CreatedBy           int64
	CreatedByName       string
	CreatedAt           time.Time
	UpdatedAt           time.Time
	RowVersion          int
}

// LineRow is a persisted document line.
type LineRow struct {
	LineNo      int
	ProductID   int64
	ProductCode string
	ProductName string
	Spec        string
	UnitName    string
	Quantity    dec.D
	UnitPrice   dec.D
	Amount      dec.D
	Remark      string
}

// ClauseRow is a persisted document clause snapshot row.
type ClauseRow struct {
	ClauseID int64
	SeqNo    int
	Title    string
	Content  string
}

// CustomerSnapshot is the customer data copied onto a document.
type CustomerSnapshot struct {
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
}

// DefaultsDTO is returned by GET /doc-types/{id}/customers/{customer_id}/defaults.
type DefaultsDTO struct {
	TemplateID        string                           `json:"template_id"`
	TemplateVersion   int                              `json:"template_version"`
	Clauses           []DocumentClauseDTO              `json:"clauses"`
	CustomerEmployees []masterdata.CustomerEmployeeDTO `json:"customer_employees"`
	CustomerSnapshot  CustomerSnapshot                 `json:"customer_snapshot"`
}

// TemplateOption is an active template of a doc type (for template switching).
type TemplateOption struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Version   int    `json:"current_version"`
	IsDefault bool   `json:"is_default"`
	PageSize  string `json:"page_size"`
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
