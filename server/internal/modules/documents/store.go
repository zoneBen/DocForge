package documents

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"docforge/server/internal/core/clock"
	"docforge/server/internal/core/database"
	"docforge/server/internal/core/dec"
)

// ErrNotFound signals a missing document or type.
var ErrNotFound = errors.New("documents: not found")

// ErrDuplicate signals a duplicate doc type code or doc number.
var ErrDuplicate = errors.New("documents: duplicate")

// Store holds document SQL.
type Store struct {
	db  *sql.DB
	now clock.Clock
}

// NewStore builds the document store.
func NewStore(db *sql.DB, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, now: now}
}

// DB exposes the pool (used for transactions).
func (s *Store) DB() *sql.DB { return s.db }

// DocTypeRow is the persisted document type.
type DocTypeRow struct {
	ID           int64
	Code         string
	Name         string
	Builtin      bool
	Enabled      bool
	NumberRule   NumberRule
	CustomFields []CustomFieldDef
	Schema       InfoSchema
	SortNo       int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// ToDTO converts a doc type row.
func (t DocTypeRow) ToDTO() DocTypeDTO {
	fields := t.CustomFields
	if fields == nil {
		fields = []CustomFieldDef{}
	}
	return DocTypeDTO{
		ID:           itoa(t.ID),
		Code:         t.Code,
		Name:         t.Name,
		Builtin:      t.Builtin,
		Enabled:      t.Enabled,
		NumberRule:   t.NumberRule,
		CustomFields: fields,
		Schema:       t.Schema,
		SortNo:       t.SortNo,
		CreatedAt:    t.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:    t.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

const docTypeCols = `id, code, name, builtin, enabled, number_rule_json, custom_fields_json, COALESCE(schema_json, ''), sort_no, created_at, updated_at`

func scanDocType(row interface{ Scan(...any) error }) (*DocTypeRow, error) {
	var t DocTypeRow
	var ruleJSON string
	var customJSON sql.NullString
	var schemaJSON string
	if err := row.Scan(&t.ID, &t.Code, &t.Name, &t.Builtin, &t.Enabled, &ruleJSON, &customJSON, &schemaJSON, &t.SortNo, &t.CreatedAt, &t.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if ruleJSON != "" {
		_ = json.Unmarshal([]byte(ruleJSON), &t.NumberRule)
	}
	if customJSON.Valid && customJSON.String != "" {
		_ = json.Unmarshal([]byte(customJSON.String), &t.CustomFields)
	}
	t.Schema = DefaultInfoSchema()
	if strings.TrimSpace(schemaJSON) != "" {
		var parsed InfoSchema
		if err := json.Unmarshal([]byte(schemaJSON), &parsed); err == nil {
			if normalized, nerr := normalizeInfoSchema(parsed); nerr == nil {
				t.Schema = normalized
			}
		}
	}
	return &t, nil
}

// ListDocTypes returns non-deleted doc types.
func (s *Store) ListDocTypes(ctx context.Context, enabled *bool) ([]DocTypeRow, error) {
	where := "deleted_at IS NULL"
	args := []any{}
	if enabled != nil {
		where += " AND enabled = ?"
		args = append(args, *enabled)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+docTypeCols+` FROM doc_type WHERE `+where+` ORDER BY sort_no ASC, id ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DocTypeRow{}
	for rows.Next() {
		t, err := scanDocType(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// GetDocType loads one doc type.
func (s *Store) GetDocType(ctx context.Context, id int64) (*DocTypeRow, error) {
	return scanDocType(s.db.QueryRowContext(ctx, `SELECT `+docTypeCols+` FROM doc_type WHERE id = ? AND deleted_at IS NULL`, id))
}

// GetDocTypeByCode loads a doc type by code.
func (s *Store) GetDocTypeByCode(ctx context.Context, code string) (*DocTypeRow, error) {
	return scanDocType(s.db.QueryRowContext(ctx, `SELECT `+docTypeCols+` FROM doc_type WHERE code = ? AND deleted_at IS NULL`, code))
}

// DocTypeCodeExists checks code uniqueness.
func (s *Store) DocTypeCodeExists(ctx context.Context, code string, excludeID int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM doc_type WHERE code = ? AND id <> ? LIMIT 1`, code, excludeID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// InsertDocType inserts a doc type and returns its id.
func (s *Store) InsertDocType(ctx context.Context, t DocTypeRow) (int64, error) {
	ruleJSON, err := json.Marshal(t.NumberRule)
	if err != nil {
		return 0, err
	}
	customJSON := "[]"
	if len(t.CustomFields) > 0 {
		b, err := json.Marshal(t.CustomFields)
		if err != nil {
			return 0, err
		}
		customJSON = string(b)
	}
	now := s.now.Now()
	schemaJSON, err := json.Marshal(t.Schema)
	if err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO doc_type (code, name, builtin, enabled, number_rule_json, custom_fields_json, schema_json, sort_no, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.Code, t.Name, t.Builtin, t.Enabled, string(ruleJSON), customJSON, string(schemaJSON), t.SortNo, now, now)
	if err != nil {
		if isDup(err) {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateDocType updates a doc type.
func (s *Store) UpdateDocType(ctx context.Context, t DocTypeRow) error {
	ruleJSON, err := json.Marshal(t.NumberRule)
	if err != nil {
		return err
	}
	customJSON := "[]"
	if len(t.CustomFields) > 0 {
		b, err := json.Marshal(t.CustomFields)
		if err != nil {
			return err
		}
		customJSON = string(b)
	}
	schemaJSON, err := json.Marshal(t.Schema)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE doc_type SET name = ?, enabled = ?, number_rule_json = ?, custom_fields_json = ?, schema_json = ?, sort_no = ? WHERE id = ? AND deleted_at IS NULL`,
		t.Name, t.Enabled, string(ruleJSON), customJSON, string(schemaJSON), t.SortNo, t.ID)
	return err
}

// SoftDeleteDocType soft-deletes a doc type.
func (s *Store) SoftDeleteDocType(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE doc_type SET deleted_at = ?, enabled = 0 WHERE id = ? AND deleted_at IS NULL`, s.now.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DocTypeHasDocuments reports whether documents exist for a type.
func (s *Store) DocTypeHasDocuments(ctx context.Context, id int64) (bool, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM biz_document WHERE doc_type_id = ? AND deleted_at IS NULL`, id).Scan(&n)
	return n > 0, err
}

// NextNumber allocates the next document number inside tx.
func (s *Store) NextNumber(ctx context.Context, tx *sql.Tx, docTypeID int64, rule NumberRule, docDate time.Time) (string, error) {
	periodKey := rule.PeriodKey(docDate)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO doc_number_sequence (doc_type_id, period_key, current_value) VALUES (?, ?, 0)
		ON DUPLICATE KEY UPDATE current_value = current_value`, docTypeID, periodKey); err != nil {
		return "", err
	}
	var cur int
	if err := tx.QueryRowContext(ctx, `SELECT current_value FROM doc_number_sequence WHERE doc_type_id = ? AND period_key = ? FOR UPDATE`, docTypeID, periodKey).Scan(&cur); err != nil {
		return "", err
	}
	next := cur + 1
	if _, err := tx.ExecContext(ctx, `UPDATE doc_number_sequence SET current_value = ? WHERE doc_type_id = ? AND period_key = ?`, next, docTypeID, periodKey); err != nil {
		return "", err
	}
	return rule.FormatNumber(docDate, next), nil
}

// PreviewNextNumber computes the next number without consuming it.
func (s *Store) PreviewNextNumber(ctx context.Context, docTypeID int64, rule NumberRule, docDate time.Time) (string, error) {
	periodKey := rule.PeriodKey(docDate)
	var cur int
	err := s.db.QueryRowContext(ctx, `SELECT current_value FROM doc_number_sequence WHERE doc_type_id = ? AND period_key = ?`, docTypeID, periodKey).Scan(&cur)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	return rule.FormatNumber(docDate, cur+1), nil
}

// Document column list (with joins for display names).
const documentSelect = `
SELECT d.id, d.doc_no, d.doc_type_id, t.code, t.name, d.customer_id,
       COALESCE(d.template_id, 0), COALESCE(d.template_version, 0), d.status, d.title, d.doc_date,
       COALESCE(d.customer_code, ''), d.customer_name, COALESCE(d.customer_short_name, ''), COALESCE(d.customer_contact, ''),
       COALESCE(d.customer_phone, ''), COALESCE(d.customer_email, ''), COALESCE(d.customer_address, ''),
       COALESCE(d.customer_tax_no, ''), COALESCE(d.customer_bank_name, ''), COALESCE(d.customer_bank_account, ''),
       COALESCE(d.customer_contact_role, ''), COALESCE(d.customer_employee_id, 0), COALESCE(d.employee_id, 0),
       COALESCE(d.employee_name, ''), COALESCE(d.employee_role, ''), COALESCE(d.employee_phone, ''),
       d.total_qty, d.total_amount, COALESCE(d.remark, ''), d.custom_fields_json,
       d.confirmed_at, COALESCE(d.confirmed_by, 0), COALESCE(cb.display_name, ''),
       d.voided_at, COALESCE(d.voided_by, 0), COALESCE(vb.display_name, ''), COALESCE(d.void_reason, ''),
       COALESCE(d.created_by, 0), COALESCE(cr.display_name, COALESCE(d.created_by_name, '')), d.created_at, d.updated_at, d.row_version
FROM biz_document d
JOIN doc_type t ON t.id = d.doc_type_id
LEFT JOIN sys_user cb ON cb.id = d.confirmed_by
LEFT JOIN sys_user vb ON vb.id = d.voided_by
LEFT JOIN sys_user cr ON cr.id = d.created_by`

func scanDocument(row interface{ Scan(...any) error }) (*DocumentRow, error) {
	var d DocumentRow
	var custom sql.NullString
	var confirmedAt, voidedAt sql.NullTime
	if err := row.Scan(&d.ID, &d.DocNo, &d.DocTypeID, &d.DocTypeCode, &d.DocTypeName, &d.CustomerID,
		&d.TemplateID, &d.TemplateVersion, &d.Status, &d.Title, &d.DocDate,
		&d.CustomerCode, &d.CustomerName, &d.CustomerShortName, &d.CustomerContact,
		&d.CustomerPhone, &d.CustomerEmail, &d.CustomerAddress,
		&d.CustomerTaxNo, &d.CustomerBankName, &d.CustomerBankAccount,
		&d.CustomerContactRole, &d.CustomerEmployeeID, &d.EmployeeID,
		&d.EmployeeName, &d.EmployeeRole, &d.EmployeePhone,
		&d.TotalQty, &d.TotalAmount, &d.Remark, &custom,
		&confirmedAt, &d.ConfirmedBy, &d.ConfirmedByName,
		&voidedAt, &d.VoidedBy, &d.VoidedByName, &d.VoidReason,
		&d.CreatedBy, &d.CreatedByName, &d.CreatedAt, &d.UpdatedAt, &d.RowVersion); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if confirmedAt.Valid {
		t := confirmedAt.Time
		d.ConfirmedAt = &t
	}
	if voidedAt.Valid {
		t := voidedAt.Time
		d.VoidedAt = &t
	}
	d.CustomFields = decodeCustomFields(custom)
	return &d, nil
}

func decodeCustomFields(raw sql.NullString) map[string]string {
	out := map[string]string{}
	if !raw.Valid || raw.String == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw.String), &out); err == nil {
		return out
	}
	var generic map[string]any
	if err := json.Unmarshal([]byte(raw.String), &generic); err == nil {
		for k, v := range generic {
			switch tv := v.(type) {
			case nil:
				out[k] = ""
			case string:
				out[k] = tv
			case bool:
				if tv {
					out[k] = "true"
				} else {
					out[k] = "false"
				}
			default:
				b, _ := json.Marshal(tv)
				out[k] = string(b)
			}
		}
	}
	return out
}

// GetDocument loads a non-deleted document.
func (s *Store) GetDocument(ctx context.Context, id int64) (*DocumentRow, error) {
	return scanDocument(s.db.QueryRowContext(ctx, documentSelect+` WHERE d.id = ? AND d.deleted_at IS NULL`, id))
}

// GetDocumentForUpdate locks the document row inside tx (the lock is taken on
// biz_document only, then the joined view is read).
func (s *Store) GetDocumentForUpdate(ctx context.Context, tx *sql.Tx, id int64) (*DocumentRow, error) {
	var lockedID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM biz_document WHERE id = ? AND deleted_at IS NULL FOR UPDATE`, id).Scan(&lockedID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return scanDocument(tx.QueryRowContext(ctx, documentSelect+` WHERE d.id = ?`, id))
}

// GetLinesForUpdate reads lines inside tx.
func (s *Store) GetLinesTxRows(ctx context.Context, tx *sql.Tx, docID int64) ([]LineRow, error) {
	return s.GetLinesTx(ctx, tx, docID)
}

// ListDocuments returns filtered, paged documents.
func (s *Store) ListDocuments(ctx context.Context, f ListFilter, offset, limit int) ([]DocumentRow, int64, error) {
	where := []string{"d.deleted_at IS NULL"}
	args := []any{}
	if f.DocTypeID > 0 {
		where = append(where, "d.doc_type_id = ?")
		args = append(args, f.DocTypeID)
	}
	if f.CustomerID > 0 {
		where = append(where, "d.customer_id = ?")
		args = append(args, f.CustomerID)
	}
	if f.Status != "" {
		where = append(where, "d.status = ?")
		args = append(args, f.Status)
	}
	if f.DateFrom != "" {
		where = append(where, "d.doc_date >= ?")
		args = append(args, f.DateFrom)
	}
	if f.DateTo != "" {
		where = append(where, "d.doc_date <= ?")
		args = append(args, f.DateTo)
	}
	if f.Q != "" {
		like := "%" + f.Q + "%"
		where = append(where, "(d.doc_no LIKE ? OR d.title LIKE ? OR d.customer_name LIKE ?)")
		args = append(args, like, like, like)
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM biz_document d WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, documentSelect+` WHERE `+cond+` ORDER BY d.doc_date DESC, d.id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []DocumentRow{}
	for rows.Next() {
		d, err := scanDocument(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *d)
	}
	return out, total, rows.Err()
}

// ListFilter filters document lists.
type ListFilter struct {
	DocTypeID  int64
	CustomerID int64
	Status     string
	DateFrom   string
	DateTo     string
	Q          string
}

// InsertDocument inserts the header inside tx.
func (s *Store) InsertDocument(ctx context.Context, tx *sql.Tx, d *DocumentRow) (int64, error) {
	now := s.now.Now()
	customJSON, err := json.Marshal(d.CustomFields)
	if err != nil {
		return 0, err
	}
	if d.CustomFields == nil {
		customJSON = []byte("{}")
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO biz_document (
			doc_no, doc_type_id, customer_id, template_id, template_version, status, title, doc_date,
			customer_code, customer_name, customer_short_name, customer_contact, customer_phone, customer_email,
			customer_address, customer_tax_no, customer_bank_name, customer_bank_account,
			customer_contact_role, customer_employee_id, employee_id, employee_name, employee_role, employee_phone,
			total_qty, total_amount, remark, custom_fields_json, created_by, created_by_name, row_version, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		d.DocNo, d.DocTypeID, d.CustomerID, database.NullInt64(d.TemplateID), database.NullInt64(int64(d.TemplateVersion)),
		d.Status, d.Title, d.DocDate.Format("2006-01-02"),
		nullStr(d.CustomerCode), d.CustomerName, nullStr(d.CustomerShortName), nullStr(d.CustomerContact), nullStr(d.CustomerPhone),
		nullStr(d.CustomerEmail), nullStr(d.CustomerAddress), nullStr(d.CustomerTaxNo), nullStr(d.CustomerBankName), nullStr(d.CustomerBankAccount),
		nullStr(d.CustomerContactRole), database.NullInt64(d.CustomerEmployeeID), database.NullInt64(d.EmployeeID),
		nullStr(d.EmployeeName), nullStr(d.EmployeeRole), nullStr(d.EmployeePhone),
		d.TotalQty, d.TotalAmount, nullStr(d.Remark), string(customJSON), database.NullInt64(d.CreatedBy), nullStr(d.CreatedByName), now, now)
	if err != nil {
		if isDup(err) {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateDocument updates the header of a DRAFT with optimistic locking.
func (s *Store) UpdateDocument(ctx context.Context, tx *sql.Tx, d *DocumentRow, expectedRowVersion int) (int64, error) {
	customJSON, err := json.Marshal(d.CustomFields)
	if err != nil {
		return 0, err
	}
	if d.CustomFields == nil {
		customJSON = []byte("{}")
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE biz_document SET
			customer_id = ?, template_id = ?, template_version = ?, title = ?, doc_date = ?,
			customer_code = ?, customer_name = ?, customer_short_name = ?, customer_contact = ?, customer_phone = ?,
			customer_email = ?, customer_address = ?, customer_tax_no = ?, customer_bank_name = ?, customer_bank_account = ?,
			customer_contact_role = ?, customer_employee_id = ?, employee_id = ?, employee_name = ?, employee_role = ?, employee_phone = ?,
			total_qty = ?, total_amount = ?, remark = ?, custom_fields_json = ?, row_version = row_version + 1
		WHERE id = ? AND row_version = ? AND status = 'DRAFT' AND deleted_at IS NULL`,
		d.CustomerID, database.NullInt64(d.TemplateID), database.NullInt64(int64(d.TemplateVersion)), d.Title, d.DocDate.Format("2006-01-02"),
		nullStr(d.CustomerCode), d.CustomerName, nullStr(d.CustomerShortName), nullStr(d.CustomerContact), nullStr(d.CustomerPhone),
		nullStr(d.CustomerEmail), nullStr(d.CustomerAddress), nullStr(d.CustomerTaxNo), nullStr(d.CustomerBankName), nullStr(d.CustomerBankAccount),
		nullStr(d.CustomerContactRole), database.NullInt64(d.CustomerEmployeeID), database.NullInt64(d.EmployeeID),
		nullStr(d.EmployeeName), nullStr(d.EmployeeRole), nullStr(d.EmployeePhone),
		d.TotalQty, d.TotalAmount, nullStr(d.Remark), string(customJSON), d.ID, expectedRowVersion)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return n, err
}

// SoftDeleteDocument soft-deletes a DRAFT.
func (s *Store) SoftDeleteDocument(ctx context.Context, tx *sql.Tx, id int64) (int64, error) {
	res, err := tx.ExecContext(ctx, `UPDATE biz_document SET deleted_at = ?, row_version = row_version + 1 WHERE id = ? AND status = 'DRAFT' AND deleted_at IS NULL`, s.now.Now(), id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// MarkConfirmed locks nothing; caller must hold FOR UPDATE. It updates status and template.
func (s *Store) MarkConfirmed(ctx context.Context, tx *sql.Tx, id, userID, templateID int64, templateVersion int, totalQty, totalAmount dec.D, at time.Time) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE biz_document SET status = 'CONFIRMED', confirmed_at = ?, confirmed_by = ?, template_id = ?, template_version = ?,
		       total_qty = ?, total_amount = ?, row_version = row_version + 1
		WHERE id = ? AND status = 'DRAFT' AND deleted_at IS NULL`,
		at, userID, database.NullInt64(templateID), database.NullInt64(int64(templateVersion)), totalQty, totalAmount, id)
	return err
}

// MarkVoid changes a CONFIRMED document to VOID.
func (s *Store) MarkVoid(ctx context.Context, tx *sql.Tx, id, userID int64, reason string, at time.Time) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE biz_document SET status = 'VOID', voided_at = ?, voided_by = ?, void_reason = ?, row_version = row_version + 1
		WHERE id = ? AND status = 'CONFIRMED' AND deleted_at IS NULL`, at, userID, reason, id)
	return err
}

// ReplaceLines deletes and re-inserts document lines inside tx.
func (s *Store) ReplaceLines(ctx context.Context, tx *sql.Tx, docID int64, lines []LineRow) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM biz_document_line WHERE document_id = ?`, docID); err != nil {
		return err
	}
	for i, l := range lines {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO biz_document_line (document_id, line_no, product_id, product_code, product_name, spec, unit_name, quantity, unit_price, amount, remark, sort_no)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			docID, l.LineNo, database.NullInt64(l.ProductID), nullStr(l.ProductCode), l.ProductName, nullStr(l.Spec), nullStr(l.UnitName),
			l.Quantity, l.UnitPrice, l.Amount, nullStr(l.Remark), i+1); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceClauses deletes and re-inserts clause snapshots inside tx.
func (s *Store) ReplaceClauses(ctx context.Context, tx *sql.Tx, docID int64, clauses []ClauseRow) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM biz_document_clause WHERE document_id = ?`, docID); err != nil {
		return err
	}
	for i, c := range clauses {
		seq := c.SeqNo
		if seq <= 0 {
			seq = i + 1
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO biz_document_clause (document_id, clause_id, seq_no, title, content) VALUES (?, ?, ?, ?, ?)`,
			docID, database.NullInt64(c.ClauseID), seq, nullStr(c.Title), c.Content); err != nil {
			return err
		}
	}
	return nil
}

// GetLines loads the lines of a document.
func (s *Store) GetLines(ctx context.Context, docID int64) ([]LineRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT line_no, COALESCE(product_id, 0), COALESCE(product_code, ''), product_name, COALESCE(spec, ''),
		       COALESCE(unit_name, ''), quantity, unit_price, amount, COALESCE(remark, '')
		FROM biz_document_line WHERE document_id = ? ORDER BY line_no ASC, sort_no ASC`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LineRow{}
	for rows.Next() {
		var l LineRow
		if err := rows.Scan(&l.LineNo, &l.ProductID, &l.ProductCode, &l.ProductName, &l.Spec, &l.UnitName,
			&l.Quantity, &l.UnitPrice, &l.Amount, &l.Remark); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// GetClauses loads the clause snapshots of a document.
func (s *Store) GetClauses(ctx context.Context, docID int64) ([]ClauseRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT COALESCE(clause_id, 0), seq_no, COALESCE(title, ''), content
		FROM biz_document_clause WHERE document_id = ? ORDER BY seq_no ASC, id ASC`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ClauseRow{}
	for rows.Next() {
		var c ClauseRow
		if err := rows.Scan(&c.ClauseID, &c.SeqNo, &c.Title, &c.Content); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetLinesTx loads lines inside tx.
func (s *Store) GetLinesTx(ctx context.Context, tx *sql.Tx, docID int64) ([]LineRow, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT line_no, COALESCE(product_id, 0), COALESCE(product_code, ''), product_name, COALESCE(spec, ''),
		       COALESCE(unit_name, ''), quantity, unit_price, amount, COALESCE(remark, '')
		FROM biz_document_line WHERE document_id = ? ORDER BY line_no ASC, sort_no ASC`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LineRow{}
	for rows.Next() {
		var l LineRow
		if err := rows.Scan(&l.LineNo, &l.ProductID, &l.ProductCode, &l.ProductName, &l.Spec, &l.UnitName,
			&l.Quantity, &l.UnitPrice, &l.Amount, &l.Remark); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ProductInfo is a minimal product lookup row.
type ProductInfo struct {
	ID      int64
	Code    string
	Name    string
	Spec    string
	Unit    string
	Enabled bool
}

// GetProduct loads a product for validation/fill.
func (s *Store) GetProduct(ctx context.Context, id int64) (*ProductInfo, error) {
	var p ProductInfo
	err := s.db.QueryRowContext(ctx, `SELECT id, code, name, COALESCE(spec, ''), COALESCE(unit, ''), enabled FROM md_product WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&p.ID, &p.Code, &p.Name, &p.Spec, &p.Unit, &p.Enabled)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

// TemplateInfo is a minimal template lookup row.
type TemplateInfo struct {
	ID        int64
	Name      string
	Status    string
	Version   int
	DocTypeID int64
	IsDefault bool
}

// GetTemplate loads a template for validation.
func (s *Store) GetTemplate(ctx context.Context, id int64) (*TemplateInfo, error) {
	var t TemplateInfo
	err := s.db.QueryRowContext(ctx, `SELECT id, name, status, current_version, doc_type_id, is_default FROM doc_template WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&t.ID, &t.Name, &t.Status, &t.Version, &t.DocTypeID, &t.IsDefault)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func isDup(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Error 1062") || strings.Contains(msg, "Duplicate entry")
}
