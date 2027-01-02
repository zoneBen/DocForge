package printing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"docforge/server/internal/core/clock"
	"docforge/server/internal/core/database"
	"docforge/server/internal/modules/documents"
)

// ErrNotFound signals a missing printing row.
var ErrNotFound = errors.New("printing: not found")

// ErrDuplicate signals a duplicate template code.
var ErrDuplicate = errors.New("printing: duplicate")

// Store holds printing SQL.
type Store struct {
	db  *sql.DB
	now clock.Clock
}

// NewStore builds the printing store.
func NewStore(db *sql.DB, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, now: now}
}

// DB exposes the pool.
func (s *Store) DB() *sql.DB { return s.db }

// ---- templates ----

// TemplateRow is a persisted template with its current model.
type TemplateRow struct {
	ID             int64
	Code           string
	Name           string
	DocTypeID      int64
	DocTypeCode    string
	DocTypeName    string
	Status         string
	CurrentVersion int
	IsDefault      bool
	PageSize       string
	Orientation    string
	DefaultPrinter string
	Model          TemplateModel
	CreatedBy      int64
	CreatedByName  string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

const templateSelect = `
SELECT t.id, t.code, t.name, t.doc_type_id, dt.code, dt.name, t.status, t.current_version, t.is_default,
       t.page_size, t.orientation, COALESCE(t.default_printer, ''), t.model_json, COALESCE(t.created_by, 0),
       COALESCE(NULLIF(u.display_name, ''), u.username, ''),
       t.created_at, t.updated_at
FROM doc_template t
JOIN doc_type dt ON dt.id = t.doc_type_id
LEFT JOIN sys_user u ON u.id = t.created_by`

func scanTemplate(row interface{ Scan(...any) error }) (*TemplateRow, error) {
	var t TemplateRow
	var modelJSON []byte
	if err := row.Scan(&t.ID, &t.Code, &t.Name, &t.DocTypeID, &t.DocTypeCode, &t.DocTypeName, &t.Status,
		&t.CurrentVersion, &t.IsDefault, &t.PageSize, &t.Orientation, &t.DefaultPrinter, &modelJSON,
		&t.CreatedBy, &t.CreatedByName, &t.CreatedAt, &t.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if len(modelJSON) > 0 {
		_ = json.Unmarshal(modelJSON, &t.Model)
	}
	return &t, nil
}

// ListTemplates returns non-deleted templates filtered by doc type / status.
func (s *Store) ListTemplates(ctx context.Context, docTypeID int64, status string) ([]TemplateRow, error) {
	where := []string{"t.deleted_at IS NULL"}
	args := []any{}
	if docTypeID > 0 {
		where = append(where, "t.doc_type_id = ?")
		args = append(args, docTypeID)
	}
	if strings.TrimSpace(status) != "" {
		where = append(where, "t.status = ?")
		args = append(args, strings.ToUpper(strings.TrimSpace(status)))
	}
	rows, err := s.db.QueryContext(ctx, templateSelect+` WHERE `+strings.Join(where, " AND ")+` ORDER BY dt.sort_no ASC, t.is_default DESC, t.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateRow{}
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// GetTemplate loads a template by id.
func (s *Store) GetTemplate(ctx context.Context, id int64) (*TemplateRow, error) {
	return scanTemplate(s.db.QueryRowContext(ctx, templateSelect+` WHERE t.id = ? AND t.deleted_at IS NULL`, id))
}

// GetTemplateByCode loads a template by its builtin code (including soft-deleted? no).
func (s *Store) GetTemplateByCode(ctx context.Context, code string) (*TemplateRow, error) {
	return scanTemplate(s.db.QueryRowContext(ctx, templateSelect+` WHERE t.code = ? AND t.deleted_at IS NULL`, code))
}

// TemplateCodeExists checks code uniqueness.
func (s *Store) TemplateCodeExists(ctx context.Context, code string, excludeID int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM doc_template WHERE code = ? AND id <> ? LIMIT 1`, code, excludeID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// InsertTemplate inserts the template and its first version inside tx.
func (s *Store) InsertTemplate(ctx context.Context, tx *sql.Tx, t TemplateRow, changeNote string) (int64, error) {
	modelJSON, err := json.Marshal(t.Model)
	if err != nil {
		return 0, err
	}
	now := s.now.Now()
	res, err := tx.ExecContext(ctx, `
		INSERT INTO doc_template (code, name, doc_type_id, status, current_version, is_default, page_size, orientation,
			default_printer, model_json, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.Code, t.Name, t.DocTypeID, t.Status, t.CurrentVersion, t.IsDefault, t.PageSize, t.Orientation,
		database.NullString(t.DefaultPrinter), string(modelJSON), database.NullInt64(t.CreatedBy), now, now)
	if err != nil {
		if isDup(err) {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO doc_template_version (template_id, version_no, model_json, change_note, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, t.CurrentVersion, string(modelJSON), database.NullString(changeNote), database.NullInt64(t.CreatedBy), now); err != nil {
		return 0, err
	}
	return id, nil
}

// ClearOtherDefaults unsets is_default on sibling templates of the same doc type.
func (s *Store) ClearOtherDefaults(ctx context.Context, tx *sql.Tx, docTypeID, keepID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE doc_template SET is_default = 0 WHERE doc_type_id = ? AND id <> ? AND is_default = 1`, docTypeID, keepID)
	return err
}

// UpdateTemplateMeta updates metadata fields.
func (s *Store) UpdateTemplateMeta(ctx context.Context, tx *sql.Tx, id int64, name, status string, isDefault bool, defaultPrinter, pageSize, orientation string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE doc_template SET name = ?, status = ?, is_default = ?, default_printer = ?, page_size = ?, orientation = ?
		WHERE id = ? AND deleted_at IS NULL`,
		name, status, isDefault, database.NullString(defaultPrinter), pageSize, orientation, id)
	return err
}

// SaveTemplateVersion stores a new model version and updates the template row.
func (s *Store) SaveTemplateVersion(ctx context.Context, tx *sql.Tx, id int64, version int, model TemplateModel, pageSize, orientation, changeNote string, createdBy int64, name string, status string, isDefault bool, defaultPrinter string) error {
	modelJSON, err := json.Marshal(model)
	if err != nil {
		return err
	}
	now := s.now.Now()
	if _, err := tx.ExecContext(ctx, `
		UPDATE doc_template SET name = ?, status = ?, is_default = ?, default_printer = ?, page_size = ?, orientation = ?,
			current_version = ?, model_json = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL`,
		name, status, isDefault, database.NullString(defaultPrinter), pageSize, orientation, version, string(modelJSON), now, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO doc_template_version (template_id, version_no, model_json, change_note, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, version, string(modelJSON), database.NullString(changeNote), database.NullInt64(createdBy), now)
	return err
}

// SoftDeleteTemplate soft-deletes a template and removes its bindings.
func (s *Store) SoftDeleteTemplate(ctx context.Context, tx *sql.Tx, id int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM doc_template_binding WHERE template_id = ?`, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE doc_template SET deleted_at = ?, is_default = 0, status = 'INACTIVE' WHERE id = ? AND deleted_at IS NULL`, s.now.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// TemplateVersionRow is one template version snapshot.
type TemplateVersionRow struct {
	TemplateID    int64
	VersionNo     int
	Model         TemplateModel
	ChangeNote    string
	CreatedBy     int64
	CreatedByName string
	CreatedAt     time.Time
}

// ListVersions returns version metadata newest first.
func (s *Store) ListVersions(ctx context.Context, templateID int64) ([]TemplateVersionRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT v.template_id, v.version_no, v.model_json, COALESCE(v.change_note, ''), COALESCE(v.created_by, 0),
		       COALESCE(NULLIF(u.display_name, ''), u.username, ''), v.created_at
		FROM doc_template_version v
		LEFT JOIN sys_user u ON u.id = v.created_by
		WHERE v.template_id = ? ORDER BY v.version_no DESC`, templateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateVersionRow{}
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

// GetVersion loads one version snapshot.
func (s *Store) GetVersion(ctx context.Context, templateID int64, versionNo int) (*TemplateVersionRow, error) {
	return scanVersion(s.db.QueryRowContext(ctx, `
		SELECT v.template_id, v.version_no, v.model_json, COALESCE(v.change_note, ''), COALESCE(v.created_by, 0),
		       COALESCE(NULLIF(u.display_name, ''), u.username, ''), v.created_at
		FROM doc_template_version v
		LEFT JOIN sys_user u ON u.id = v.created_by
		WHERE v.template_id = ? AND v.version_no = ?`, templateID, versionNo))
}

func scanVersion(row interface{ Scan(...any) error }) (*TemplateVersionRow, error) {
	var v TemplateVersionRow
	var modelJSON []byte
	if err := row.Scan(&v.TemplateID, &v.VersionNo, &modelJSON, &v.ChangeNote, &v.CreatedBy, &v.CreatedByName, &v.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if len(modelJSON) > 0 {
		_ = json.Unmarshal(modelJSON, &v.Model)
	}
	return &v, nil
}

// RefreshBuiltinTemplate refreshes a builtin model only while current_version = 1.
func (s *Store) RefreshBuiltinTemplate(ctx context.Context, id int64, model TemplateModel, pageSize, orientation string) error {
	modelJSON, err := json.Marshal(model)
	if err != nil {
		return err
	}
	now := s.now.Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		UPDATE doc_template SET model_json = ?, page_size = ?, orientation = ?, updated_at = ?
		WHERE id = ? AND current_version = 1 AND deleted_at IS NULL`, string(modelJSON), pageSize, orientation, now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		if _, err := tx.ExecContext(ctx, `
			UPDATE doc_template_version SET model_json = ? WHERE template_id = ? AND version_no = 1`, string(modelJSON), id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---- template bindings ----

// TemplateBindingRow is a rendered template binding.
type TemplateBindingRow struct {
	ID             int64
	TemplateID     int64
	TemplateCode   string
	TemplateName   string
	TemplateStatus string
	DocTypeID      int64
	CustomerID     int64
	CustomerName   string
	Priority       int
	IsDefault      bool
	CreatedAt      time.Time
}

// ListTemplateBindings lists bindings (optionally by doc type).
func (s *Store) ListTemplateBindings(ctx context.Context, docTypeID int64) ([]TemplateBindingRow, error) {
	where := "1=1"
	args := []any{}
	if docTypeID > 0 {
		where = "b.doc_type_id = ?"
		args = append(args, docTypeID)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, b.template_id, t.code, t.name, t.status, b.doc_type_id, COALESCE(b.customer_id, 0),
		       COALESCE(c.name, ''), b.priority, b.is_default, b.created_at
		FROM doc_template_binding b
		JOIN doc_template t ON t.id = b.template_id
		LEFT JOIN md_customer c ON c.id = b.customer_id
		WHERE `+where+` ORDER BY b.doc_type_id ASC, (b.customer_id IS NOT NULL), b.priority ASC, b.id ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TemplateBindingRow{}
	for rows.Next() {
		var b TemplateBindingRow
		if err := rows.Scan(&b.ID, &b.TemplateID, &b.TemplateCode, &b.TemplateName, &b.TemplateStatus,
			&b.DocTypeID, &b.CustomerID, &b.CustomerName, &b.Priority, &b.IsDefault, &b.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ReplaceTemplateBinding replaces the (doc_type, slot) binding with a single row.
func (s *Store) ReplaceTemplateBinding(ctx context.Context, docTypeID int64, customerID *int64, templateID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if customerID != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM doc_template_binding WHERE doc_type_id = ? AND customer_id = ?`, docTypeID, *customerID); err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `DELETE FROM doc_template_binding WHERE doc_type_id = ? AND customer_id IS NULL`, docTypeID); err != nil {
			return err
		}
	}
	isDefault := customerID == nil
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO doc_template_binding (template_id, doc_type_id, customer_id, priority, is_default) VALUES (?, ?, ?, 100, ?)`,
		templateID, docTypeID, database.NullInt64(ptrVal(customerID)), isDefault); err != nil {
		return err
	}
	if isDefault {
		// Keep the template's own is_default flag in sync for the default slot.
		if _, err := tx.ExecContext(ctx, `UPDATE doc_template SET is_default = 0 WHERE doc_type_id = ? AND id <> ?`, docTypeID, templateID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE doc_template SET is_default = 1 WHERE id = ?`, templateID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func ptrVal(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func (s *Store) resolveBindingTemplate(ctx context.Context, docTypeID int64, customerID *int64) (int64, int, error) {
	var id int64
	var version int
	var err error
	if customerID != nil {
		err = s.db.QueryRowContext(ctx, `
			SELECT t.id, t.current_version FROM doc_template_binding b
			JOIN doc_template t ON t.id = b.template_id AND t.deleted_at IS NULL AND t.status = 'ACTIVE'
			WHERE b.doc_type_id = ? AND b.customer_id = ?
			ORDER BY b.priority ASC, b.id ASC LIMIT 1`, docTypeID, *customerID).Scan(&id, &version)
	} else {
		err = s.db.QueryRowContext(ctx, `
			SELECT t.id, t.current_version FROM doc_template_binding b
			JOIN doc_template t ON t.id = b.template_id AND t.deleted_at IS NULL AND t.status = 'ACTIVE'
			WHERE b.doc_type_id = ? AND b.customer_id IS NULL
			ORDER BY b.is_default DESC, b.priority ASC, b.id ASC LIMIT 1`, docTypeID).Scan(&id, &version)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	return id, version, err
}

// ResolveDefaultTemplate follows the documented fallback chain (§5.5).
func (s *Store) ResolveDefaultTemplate(ctx context.Context, docTypeID, customerID int64) (int64, int, error) {
	if customerID > 0 {
		id, ver, err := s.resolveBindingTemplate(ctx, docTypeID, &customerID)
		if err != nil || id > 0 {
			return id, ver, err
		}
	}
	if id, ver, err := s.resolveBindingTemplate(ctx, docTypeID, nil); err != nil || id > 0 {
		return id, ver, err
	}
	var id int64
	var version int
	err := s.db.QueryRowContext(ctx, `
		SELECT id, current_version FROM doc_template
		WHERE doc_type_id = ? AND is_default = 1 AND status = 'ACTIVE' AND deleted_at IS NULL
		ORDER BY updated_at DESC, id DESC LIMIT 1`, docTypeID).Scan(&id, &version)
	if err == nil {
		return id, version, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, err
	}
	err = s.db.QueryRowContext(ctx, `
		SELECT id, current_version FROM doc_template
		WHERE doc_type_id = ? AND status = 'ACTIVE' AND deleted_at IS NULL
		ORDER BY updated_at DESC, id DESC LIMIT 1`, docTypeID).Scan(&id, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	return id, version, err
}

// ---- company / assets ----

// CompanyInfo is the company profile row used for rendering.
type CompanyInfo struct {
	Name            string
	ShortName       string
	Address         string
	Phone           string
	Email           string
	TaxNo           string
	BankName        string
	BankAccount     string
	LogoFileID      int64
	SealFileID      int64
	SignatureFileID int64
}

// GetCompany loads the single company row.
func (s *Store) GetCompany(ctx context.Context) (*CompanyInfo, error) {
	var c CompanyInfo
	var shortName, address, phone, email, taxNo, bankName, bankAccount sql.NullString
	var logo, seal, sig sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT name, short_name, address, phone, email, tax_no, bank_name, bank_account, logo_file_id, seal_file_id, signature_file_id
		FROM sys_company WHERE id = 1`).
		Scan(&c.Name, &shortName, &address, &phone, &email, &taxNo, &bankName, &bankAccount, &logo, &seal, &sig)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &CompanyInfo{Name: "我的公司"}, nil
		}
		return nil, err
	}
	c.ShortName = shortName.String
	c.Address = address.String
	c.Phone = phone.String
	c.Email = email.String
	c.TaxNo = taxNo.String
	c.BankName = bankName.String
	c.BankAccount = bankAccount.String
	c.LogoFileID = logo.Int64
	c.SealFileID = seal.Int64
	c.SignatureFileID = sig.Int64
	return &c, nil
}

// AssetFile describes one uploaded ASSET file.
type AssetFile struct {
	ID       int64
	FileName string
	Mime     string
}

// ListAssetFiles lists ASSET-kind uploads.
func (s *Store) ListAssetFiles(ctx context.Context) ([]AssetFile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, file_name, mime FROM sys_file WHERE kind = 'ASSET' ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AssetFile{}
	for rows.Next() {
		var f AssetFile
		if err := rows.Scan(&f.ID, &f.FileName, &f.Mime); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ---- documents for print ----

// GetDocumentForPrint loads a document for rendering (any non-deleted status).
func (s *Store) GetDocumentForPrint(ctx context.Context, id int64) (*PrintDocument, error) {
	pd := &PrintDocument{CustomFields: map[string]string{}}
	var custom sql.NullString
	var confirmedAt, voidedAt sql.NullTime
	var docNo, docTypeCode, docTypeName, title, status, remark string
	var createdAt, updatedAt time.Time
	var customCode, customShort, customContact, customPhone, customEmail sql.NullString
	var customAddr, customTax, customBank, customBankAcc sql.NullString
	var creatorName sql.NullString
	var totalQty, totalAmount decimal.Decimal
	var templateVersion sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT d.id, d.doc_no, d.doc_type_id, t.code, t.name, d.title, d.doc_date, d.status, COALESCE(d.remark, ''),
		       d.total_qty, d.total_amount, d.custom_fields_json, COALESCE(d.template_id, 0), d.template_version,
		       d.customer_id, COALESCE(d.customer_code, ''), d.customer_name, COALESCE(d.customer_short_name, ''),
		       COALESCE(d.customer_contact, ''), COALESCE(d.customer_phone, ''), COALESCE(d.customer_email, ''),
		       COALESCE(d.customer_address, ''), COALESCE(d.customer_tax_no, ''), COALESCE(d.customer_bank_name, ''),
		       COALESCE(d.customer_bank_account, ''), COALESCE(d.customer_contact_role, ''),
		       COALESCE(d.employee_name, ''), COALESCE(d.employee_role, ''), COALESCE(d.employee_phone, ''),
		       COALESCE(d.created_by_name, ''), d.confirmed_at, d.voided_at,
		       COALESCE(d.void_reason, ''), d.created_at, d.updated_at
		FROM biz_document d JOIN doc_type t ON t.id = d.doc_type_id
		WHERE d.id = ? AND d.deleted_at IS NULL`, id).
		Scan(&pd.ID, &docNo, &pd.DocTypeID, &docTypeCode, &docTypeName, &title, &pd.DocDate, &status, &remark,
			&totalQty, &totalAmount, &custom, &pd.TemplateID, &templateVersion,
			&pd.CustomerID, &customCode, &pd.CustomerName, &customShort,
			&customContact, &customPhone, &customEmail, &customAddr, &customTax, &customBank, &customBankAcc,
			&pd.CustomerContactRole, &pd.EmployeeName, &pd.EmployeeRole, &pd.EmployeePhone,
			&creatorName, &confirmedAt, &voidedAt, &pd.VoidReason, &createdAt, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	pd.DocNo = docNo
	pd.DocTypeCode = docTypeCode
	pd.DocTypeName = docTypeName
	pd.Title = title
	pd.Status = status
	pd.Remark = remark
	pd.TotalQty = totalQty
	pd.TotalAmount = totalAmount
	if custom.Valid && custom.String != "" {
		_ = json.Unmarshal([]byte(custom.String), &pd.CustomFields)
	}
	pd.TemplateVersion = int(templateVersion.Int64)
	pd.CustomerCode = customCode.String
	pd.CustomerShortName = customShort.String
	pd.CustomerContact = customContact.String
	pd.CustomerPhone = customPhone.String
	pd.CustomerEmail = customEmail.String
	pd.CustomerAddress = customAddr.String
	pd.CustomerTaxNo = customTax.String
	pd.CustomerBankName = customBank.String
	pd.CustomerBankAccount = customBankAcc.String
	pd.CreatedByName = creatorName.String
	if confirmedAt.Valid {
		t := confirmedAt.Time
		pd.ConfirmedAt = &t
	}
	if voidedAt.Valid {
		t := voidedAt.Time
		pd.VoidedAt = &t
	}
	_ = createdAt
	_ = updatedAt

	lineRows, err := s.db.QueryContext(ctx, `
		SELECT line_no, COALESCE(product_code, ''), product_name, COALESCE(spec, ''), COALESCE(unit_name, ''),
		       quantity, unit_price, amount, COALESCE(remark, '')
		FROM biz_document_line WHERE document_id = ? ORDER BY line_no ASC, sort_no ASC`, id)
	if err != nil {
		return nil, err
	}
	for lineRows.Next() {
		var l PrintLine
		if err := lineRows.Scan(&l.LineNo, &l.ProductCode, &l.ProductName, &l.Spec, &l.UnitName, &l.Quantity, &l.UnitPrice, &l.Amount, &l.Remark); err != nil {
			lineRows.Close()
			return nil, err
		}
		pd.Lines = append(pd.Lines, l)
	}
	if err := lineRows.Err(); err != nil {
		lineRows.Close()
		return nil, err
	}
	lineRows.Close()

	clauseRows, err := s.db.QueryContext(ctx, `
		SELECT seq_no, COALESCE(title, ''), content FROM biz_document_clause WHERE document_id = ? ORDER BY seq_no ASC, id ASC`, id)
	if err != nil {
		return nil, err
	}
	for clauseRows.Next() {
		var c PrintClause
		if err := clauseRows.Scan(&c.SeqNo, &c.Title, &c.Content); err != nil {
			clauseRows.Close()
			return nil, err
		}
		pd.Clauses = append(pd.Clauses, c)
	}
	if err := clauseRows.Err(); err != nil {
		clauseRows.Close()
		return nil, err
	}
	clauseRows.Close()
	return pd, nil
}

// GetDocTypeLite returns a doc type's id, code, name, custom field defs and info schema.
func (s *Store) GetDocTypeLite(ctx context.Context, id int64) (int64, string, string, []CustomFieldLite, documents.InfoSchema, error) {
	var docTypeID int64
	var code, name string
	var customJSON, schemaJSON sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id, code, name, custom_fields_json, schema_json FROM doc_type WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&docTypeID, &code, &name, &customJSON, &schemaJSON)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, "", "", nil, documents.InfoSchema{}, ErrNotFound
		}
		return 0, "", "", nil, documents.InfoSchema{}, err
	}
	return docTypeID, code, name, parseCustomLite(customJSON), parseSchemaLite(schemaJSON), nil
}

// GetDocTypeLiteByCode loads doc type info by code.
func (s *Store) GetDocTypeLiteByCode(ctx context.Context, code string) (int64, string, []CustomFieldLite, documents.InfoSchema, error) {
	var docTypeID int64
	var name string
	var customJSON, schemaJSON sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id, name, custom_fields_json, schema_json FROM doc_type WHERE code = ? AND deleted_at IS NULL`, code).
		Scan(&docTypeID, &name, &customJSON, &schemaJSON)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, "", nil, documents.InfoSchema{}, ErrNotFound
		}
		return 0, "", nil, documents.InfoSchema{}, err
	}
	return docTypeID, name, parseCustomLite(customJSON), parseSchemaLite(schemaJSON), nil
}

// parseSchemaLite decodes the doc type info schema; legacy/missing rows fall
// back to the full schema so existing templates keep validating.
func parseSchemaLite(raw sql.NullString) documents.InfoSchema {
	if raw.Valid && strings.TrimSpace(raw.String) != "" {
		var parsed documents.InfoSchema
		if err := json.Unmarshal([]byte(raw.String), &parsed); err == nil {
			return parsed
		}
	}
	return documents.DefaultInfoSchema()
}

func parseCustomLite(raw sql.NullString) []CustomFieldLite {
	out := []CustomFieldLite{}
	if !raw.Valid || raw.String == "" {
		return out
	}
	var defs []struct {
		Key     string   `json:"key"`
		Label   string   `json:"label"`
		Type    string   `json:"type"`
		Default string   `json:"default"`
		Options []string `json:"options"`
	}
	if err := json.Unmarshal([]byte(raw.String), &defs); err != nil {
		return out
	}
	for _, d := range defs {
		out = append(out, CustomFieldLite{Key: d.Key, Label: d.Label, Type: d.Type, Default: d.Default, Options: d.Options})
	}
	return out
}

// ---- print logs ----

// PrintLogRow is a doc_print_log row.
type PrintLogRow struct {
	ID              int64
	DocumentID      int64
	TemplateID      int64
	TemplateVersion int
	UserID          int64
	Copies          int
	PageCount       int
	Result          string
	ErrorMessage    string
	FileID          int64
	PDFSHA256       string
	CreatedAt       time.Time
}

// InsertPrintLog inserts a log row and returns its id.
func (s *Store) InsertPrintLog(ctx context.Context, l PrintLogRow) (int64, error) {
	var pageCount any
	if l.PageCount > 0 {
		pageCount = l.PageCount
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO doc_print_log (document_id, template_id, template_version, user_id, copies, page_count, result, error_message, file_id, pdf_sha256, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.DocumentID, database.NullInt64(l.TemplateID), database.NullInt64(int64(l.TemplateVersion)),
		database.NullInt64(l.UserID), l.Copies, pageCount, l.Result, database.NullString(l.ErrorMessage),
		database.NullInt64(l.FileID), database.NullString(l.PDFSHA256), s.now.Now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// PrintLogDTO is the API form of a print log row.
type PrintLogDTO struct {
	ID              string `json:"id"`
	DocumentID      string `json:"document_id"`
	DocNo           string `json:"doc_no"`
	DocTypeName     string `json:"doc_type_name"`
	CustomerName    string `json:"customer_name"`
	TemplateID      string `json:"template_id"`
	TemplateName    string `json:"template_name"`
	TemplateVersion int    `json:"template_version"`
	UserID          string `json:"user_id"`
	UserName        string `json:"user_name"`
	Copies          int    `json:"copies"`
	PageCount       int    `json:"page_count"`
	Result          string `json:"result"`
	ErrorMessage    string `json:"error_message"`
	FileID          string `json:"file_id"`
	PDFSHA256       string `json:"pdf_sha256"`
	CreatedAt       string `json:"created_at"`
}

const printLogSelect = `
SELECT l.id, l.document_id, COALESCE(d.doc_no, ''), COALESCE(t2.name, ''), COALESCE(d.customer_name, ''),
       COALESCE(l.template_id, 0), COALESCE(t.name, ''), COALESCE(l.template_version, 0),
       COALESCE(l.user_id, 0), COALESCE(NULLIF(u.display_name, ''), u.username, ''),
       l.copies, COALESCE(l.page_count, 0), l.result, COALESCE(l.error_message, ''),
       COALESCE(l.file_id, 0), COALESCE(l.pdf_sha256, ''), l.created_at
FROM doc_print_log l
LEFT JOIN biz_document d ON d.id = l.document_id
LEFT JOIN doc_type t2 ON t2.id = d.doc_type_id
LEFT JOIN doc_template t ON t.id = l.template_id
LEFT JOIN sys_user u ON u.id = l.user_id`

func scanPrintLog(row interface{ Scan(...any) error }) (*PrintLogDTO, error) {
	var d PrintLogDTO
	var id, docID, templateID, userID, fileID int64
	var createdAt time.Time
	if err := row.Scan(&id, &docID, &d.DocNo, &d.DocTypeName, &d.CustomerName, &templateID, &d.TemplateName,
		&d.TemplateVersion, &userID, &d.UserName, &d.Copies, &d.PageCount, &d.Result, &d.ErrorMessage,
		&fileID, &d.PDFSHA256, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	d.ID = itoa64(id)
	d.DocumentID = itoa64(docID)
	if templateID > 0 {
		d.TemplateID = itoa64(templateID)
	}
	if userID > 0 {
		d.UserID = itoa64(userID)
	}
	if fileID > 0 {
		d.FileID = itoa64(fileID)
	}
	d.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	return &d, nil
}

// ListPrintLogs lists print logs (optionally for one document).
func (s *Store) ListPrintLogs(ctx context.Context, documentID int64, offset, limit int) ([]PrintLogDTO, int64, error) {
	where := "1=1"
	args := []any{}
	if documentID > 0 {
		where = "l.document_id = ?"
		args = append(args, documentID)
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM doc_print_log l WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, printLogSelect+` WHERE `+where+` ORDER BY l.id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []PrintLogDTO{}
	for rows.Next() {
		d, err := scanPrintLog(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *d)
	}
	return out, total, rows.Err()
}

// GetPrintLog loads one print log.
func (s *Store) GetPrintLog(ctx context.Context, id int64) (*PrintLogDTO, error) {
	return scanPrintLog(s.db.QueryRowContext(ctx, printLogSelect+` WHERE l.id = ?`, id))
}

func isDup(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Error 1062") || strings.Contains(msg, "Duplicate entry")
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
