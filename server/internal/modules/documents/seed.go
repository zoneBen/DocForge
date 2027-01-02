package documents

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"

	"docforge/server/internal/modules/clauses"
)

// Builtin doc type codes (immutable).
const (
	CodeSalesContract = "SALES_CONTRACT"
	CodeSalesOrder    = "SALES_ORDER"
	CodeDeliveryNote  = "DELIVERY_NOTE"
	CodeQuotation     = "QUOTATION"
)

type builtinDocType struct {
	Code         string
	Name         string
	NumberRule   NumberRule
	CustomFields []CustomFieldDef
	SortNo       int
	ClauseCodes  []string
}

func builtinDocTypes() []builtinDocType {
	return []builtinDocType{
		{
			Code: CodeSalesContract,
			Name: "销售合同",
			NumberRule: NumberRule{
				Prefix: "HT", DateFormat: "yyyyMM", Width: 4, Reset: ResetMonth,
			},
			CustomFields: []CustomFieldDef{
				{Key: "delivery_date", Label: "交货日期", Type: "date"},
				{Key: "payment_method", Label: "付款方式", Type: "text", Default: "款到发货"},
				{Key: "valid_until", Label: "有效期至", Type: "date"},
			},
			SortNo:      10,
			ClauseCodes: []string{clauses.BuiltinSalesStandard},
		},
		{
			Code: CodeSalesOrder,
			Name: "销售订单",
			NumberRule: NumberRule{
				Prefix: "SO", DateFormat: "yyyyMMdd", Width: 4, Reset: ResetYear,
			},
			CustomFields: []CustomFieldDef{
				{Key: "delivery_date", Label: "交货日期", Type: "date"},
				{Key: "payment_method", Label: "付款方式", Type: "text", Default: "款到发货"},
			},
			SortNo:      20,
			ClauseCodes: []string{clauses.BuiltinSalesStandard},
		},
		{
			Code: CodeDeliveryNote,
			Name: "出库单",
			NumberRule: NumberRule{
				Prefix: "CK", DateFormat: "yyyyMMdd", Width: 4, Reset: ResetYear,
			},
			CustomFields: []CustomFieldDef{
				{Key: "receiver_name", Label: "收货人", Type: "text"},
				{Key: "receiver_phone", Label: "联系电话", Type: "text"},
				{Key: "receiver_address", Label: "收货地址", Type: "text"},
			},
			SortNo:      30,
			ClauseCodes: []string{clauses.BuiltinDeliverySignoff},
		},
		{
			Code: CodeQuotation,
			Name: "报价单",
			NumberRule: NumberRule{
				Prefix: "BJ", DateFormat: "yyyyMM", Width: 4, Reset: ResetMonth,
			},
			CustomFields: []CustomFieldDef{
				{Key: "valid_until", Label: "报价有效期至", Type: "date"},
			},
			SortNo:      40,
			ClauseCodes: []string{clauses.BuiltinQuotationNotes},
		},
	}
}

// Seed inserts builtin doc types, their default clause bindings and ensures
// clause bindings exist for builtin types. Idempotent; never overwrites user edits.
func Seed(ctx context.Context, db *sql.DB, logger *slog.Logger) error {
	if db == nil {
		return nil
	}
	created := 0
	schemaJSON, err := json.Marshal(DefaultInfoSchema())
	if err != nil {
		return err
	}
	for _, bt := range builtinDocTypes() {
		var id int64
		err := db.QueryRowContext(ctx, `SELECT id FROM doc_type WHERE code = ?`, bt.Code).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			ruleJSON, mErr := json.Marshal(bt.NumberRule)
			if mErr != nil {
				return mErr
			}
			customJSON, mErr := json.Marshal(bt.CustomFields)
			if mErr != nil {
				return mErr
			}
			res, inErr := db.ExecContext(ctx, `
				INSERT INTO doc_type (code, name, builtin, enabled, number_rule_json, custom_fields_json, schema_json, sort_no)
				VALUES (?, ?, 1, 1, ?, ?, ?, ?)`, bt.Code, bt.Name, string(ruleJSON), string(customJSON), string(schemaJSON), bt.SortNo)
			if inErr != nil {
				return inErr
			}
			id, _ = res.LastInsertId()
			created++
		} else if err != nil {
			return err
		}
		if err := ensureDefaultClauseBindings(ctx, db, id, bt.ClauseCodes); err != nil {
			return err
		}
	}
	// Upgrading rows created before schema_json existed: default to the full
	// schema so existing templates and documents keep working unchanged.
	if _, err := db.ExecContext(ctx, `UPDATE doc_type SET schema_json = ? WHERE schema_json IS NULL`, string(schemaJSON)); err != nil {
		return err
	}
	if logger != nil && created > 0 {
		logger.Info("seeded builtin doc types", "count", created)
	}
	return nil
}

func ensureDefaultClauseBindings(ctx context.Context, db *sql.DB, docTypeID int64, clauseCodes []string) error {
	var existing int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM doc_clause_binding WHERE doc_type_id = ? AND customer_id IS NULL`, docTypeID).Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}
	seq := 0
	for _, code := range clauseCodes {
		var clauseID int64
		err := db.QueryRowContext(ctx, `SELECT id FROM doc_clause WHERE code = ? AND deleted_at IS NULL`, code).Scan(&clauseID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		seq++
		if _, err := db.ExecContext(ctx, `
			INSERT INTO doc_clause_binding (doc_type_id, customer_id, clause_id, seq_no, enabled)
			VALUES (?, NULL, ?, ?, 1)`, docTypeID, clauseID, seq); err != nil {
			return err
		}
	}
	return nil
}
