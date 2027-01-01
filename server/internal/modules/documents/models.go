// Package documents manages document types, numbering, documents, their
// lines, clause snapshots and the draft → confirmed → void state machine.
package documents

import (
	"strconv"
	"time"

	"docforge/server/internal/core/dec"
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

// DocTypeDTO is the API representation of a document type.
type DocTypeDTO struct {
	ID           string           `json:"id"`
	Code         string           `json:"code"`
	Name         string           `json:"name"`
	Builtin      bool             `json:"builtin"`
	Enabled      bool             `json:"enabled"`
	NumberRule   NumberRule       `json:"number_rule"`
	CustomFields []CustomFieldDef `json:"custom_fields"`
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
	DocTypeID    string                `json:"doc_type_id,omitempty"`
	CustomerID   string                `json:"customer_id,omitempty"`
	Title        string                `json:"title,omitempty"`
	DocDate      string                `json:"doc_date,omitempty"`
	TemplateID   string                `json:"template_id,omitempty"`
	Remark       string                `json:"remark,omitempty"`
	CustomFields map[string]string     `json:"custom_fields,omitempty"`
	Lines        []DocumentLineInput   `json:"lines,omitempty"`
	Clauses      []DocumentClauseInput `json:"clauses,omitempty"`
}

// UpdateDocumentInput is the body for PUT /documents/{id}. Nil slices/maps keep
// the existing value.
type UpdateDocumentInput struct {
	Title        string                `json:"title,omitempty"`
	DocDate      string                `json:"doc_date,omitempty"`
	CustomerID   string                `json:"customer_id,omitempty"`
	TemplateID   string                `json:"template_id,omitempty"`
	Remark       string                `json:"remark,omitempty"`
	CustomFields map[string]string     `json:"custom_fields,omitempty"`
	Lines        []DocumentLineInput   `json:"lines,omitempty"`
	Clauses      []DocumentClauseInput `json:"clauses,omitempty"`
	RowVersion   int                   `json:"row_version,omitempty"`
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
	TemplateID       string              `json:"template_id"`
	TemplateVersion  int                 `json:"template_version"`
	Clauses          []DocumentClauseDTO `json:"clauses"`
	CustomerSnapshot CustomerSnapshot    `json:"customer_snapshot"`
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
