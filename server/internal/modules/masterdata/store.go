package masterdata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"docforge/server/internal/core/clock"
	"docforge/server/internal/core/database"
	"docforge/server/internal/core/dec"
)

// ErrNotFound signals a missing masterdata row.
var ErrNotFound = errors.New("masterdata: not found")

// ErrDuplicate signals a unique constraint conflict.
var ErrDuplicate = errors.New("masterdata: duplicate")

// Store holds masterdata SQL.
type Store struct {
	db  *sql.DB
	now clock.Clock
}

// NewStore builds the masterdata store.
func NewStore(db *sql.DB, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, now: now}
}

const customerSelect = `
SELECT c.id, c.code, c.name, COALESCE(c.short_name, ''), COALESCE(c.contact, ''), COALESCE(c.phone, ''),
       COALESCE(c.email, ''), COALESCE(c.address, ''), COALESCE(c.tax_no, ''), COALESCE(c.bank_name, ''),
       COALESCE(c.bank_account, ''), COALESCE(c.remark, ''), c.enabled, c.created_at, c.updated_at
FROM md_customer c`

func scanCustomer(row interface{ Scan(...any) error }) (*CustomerRow, error) {
	var c CustomerRow
	if err := row.Scan(&c.ID, &c.Code, &c.Name, &c.ShortName, &c.Contact, &c.Phone, &c.Email,
		&c.Address, &c.TaxNo, &c.BankName, &c.BankAccount, &c.Remark, &c.Enabled, &c.CreatedAt, &c.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

// ListCustomers returns filtered, paged customers.
func (s *Store) ListCustomers(ctx context.Context, q string, enabled *bool, offset, limit int) ([]CustomerRow, int64, error) {
	where := []string{"c.deleted_at IS NULL"}
	args := []any{}
	if q = strings.TrimSpace(q); q != "" {
		like := "%" + q + "%"
		where = append(where, "(c.code LIKE ? OR c.name LIKE ? OR c.short_name LIKE ? OR c.contact LIKE ? OR c.phone LIKE ?)")
		args = append(args, like, like, like, like, like)
	}
	if enabled != nil {
		where = append(where, "c.enabled = ?")
		args = append(args, *enabled)
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM md_customer c WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, customerSelect+` WHERE `+cond+` ORDER BY c.id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []CustomerRow{}
	for rows.Next() {
		c, err := scanCustomer(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *c)
	}
	return out, total, rows.Err()
}

// GetCustomer loads one customer (excluding soft-deleted rows).
func (s *Store) GetCustomer(ctx context.Context, id int64) (*CustomerRow, error) {
	return scanCustomer(s.db.QueryRowContext(ctx, customerSelect+` WHERE c.id = ? AND c.deleted_at IS NULL`, id))
}

// CustomerDocCount returns the number of non-deleted documents for a customer.
func (s *Store) CustomerDocCount(ctx context.Context, id int64) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM biz_document WHERE customer_id = ? AND deleted_at IS NULL`, id).Scan(&n)
	return n, err
}

// CustomerRefCount counts any references that forbid deletion.
func (s *Store) CustomerRefCount(ctx context.Context, id int64) (int64, error) {
	var total int64
	queries := []string{
		`SELECT COUNT(*) FROM biz_document WHERE customer_id = ?`,
		`SELECT COUNT(*) FROM doc_clause_binding WHERE customer_id = ?`,
		`SELECT COUNT(*) FROM doc_template_binding WHERE customer_id = ?`,
		`SELECT COUNT(*) FROM md_customer_product_memory WHERE customer_id = ?`,
	}
	for _, q := range queries {
		var n int64
		if err := s.db.QueryRowContext(ctx, q, id).Scan(&n); err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

// NextCustomerCode generates the next auto code (C0001 style).
func (s *Store) NextCustomerCode(ctx context.Context) (string, error) {
	return s.nextCode(ctx, "md_customer", "C", "code", "deleted_at IS NULL")
}

// CodeExists checks whether a customer code is taken (optionally excluding an id).
func (s *Store) CustomerCodeExists(ctx context.Context, code string, excludeID int64) (bool, error) {
	return s.codeExists(ctx, "md_customer", code, excludeID)
}

// InsertCustomer inserts a customer and returns its id.
func (s *Store) InsertCustomer(ctx context.Context, in CustomerInput, code string, enabled bool) (int64, error) {
	now := s.now.Now()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO md_customer (code, name, short_name, contact, phone, email, address, tax_no, bank_name, bank_account, remark, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		code, in.Name, nullStr(in.ShortName), nullStr(in.Contact), nullStr(in.Phone), nullStr(in.Email),
		nullStr(in.Address), nullStr(in.TaxNo), nullStr(in.BankName), nullStr(in.BankAccount), nullStr(in.Remark),
		enabled, now, now)
	if err != nil {
		if isDup(err) {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateCustomer updates a customer.
func (s *Store) UpdateCustomer(ctx context.Context, id int64, in CustomerInput, code string, enabled bool) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE md_customer SET code = ?, name = ?, short_name = ?, contact = ?, phone = ?, email = ?, address = ?,
		       tax_no = ?, bank_name = ?, bank_account = ?, remark = ?, enabled = ?
		WHERE id = ? AND deleted_at IS NULL`,
		code, in.Name, nullStr(in.ShortName), nullStr(in.Contact), nullStr(in.Phone), nullStr(in.Email),
		nullStr(in.Address), nullStr(in.TaxNo), nullStr(in.BankName), nullStr(in.BankAccount), nullStr(in.Remark),
		enabled, id)
	if err != nil {
		if isDup(err) {
			return ErrDuplicate
		}
		return err
	}
	return nil
}

// SoftDeleteCustomer marks a customer deleted and disabled.
func (s *Store) SoftDeleteCustomer(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE md_customer SET deleted_at = ?, enabled = 0 WHERE id = ? AND deleted_at IS NULL`, s.now.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

const productSelect = `
SELECT id, code, name, COALESCE(spec, ''), COALESCE(unit, ''), COALESCE(barcode, ''), COALESCE(category, ''),
       COALESCE(remark, ''), enabled, created_at, updated_at
FROM md_product`

func scanProduct(row interface{ Scan(...any) error }) (*ProductRow, error) {
	var p ProductRow
	if err := row.Scan(&p.ID, &p.Code, &p.Name, &p.Spec, &p.Unit, &p.Barcode, &p.Category,
		&p.Remark, &p.Enabled, &p.CreatedAt, &p.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

// ListProducts returns filtered, paged products.
func (s *Store) ListProducts(ctx context.Context, q, category string, enabled *bool, offset, limit int) ([]ProductRow, int64, error) {
	where := []string{"deleted_at IS NULL"}
	args := []any{}
	if q = strings.TrimSpace(q); q != "" {
		like := "%" + q + "%"
		where = append(where, "(code LIKE ? OR name LIKE ? OR spec LIKE ? OR barcode LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if category = strings.TrimSpace(category); category != "" {
		where = append(where, "category = ?")
		args = append(args, category)
	}
	if enabled != nil {
		where = append(where, "enabled = ?")
		args = append(args, *enabled)
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM md_product WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, productSelect+` WHERE `+cond+` ORDER BY id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []ProductRow{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *p)
	}
	return out, total, rows.Err()
}

// GetProduct loads one product.
func (s *Store) GetProduct(ctx context.Context, id int64) (*ProductRow, error) {
	return scanProduct(s.db.QueryRowContext(ctx, productSelect+` WHERE id = ? AND deleted_at IS NULL`, id))
}

// ProductRefCount counts references that forbid deletion.
func (s *Store) ProductRefCount(ctx context.Context, id int64) (int64, error) {
	var total int64
	for _, q := range []string{
		`SELECT COUNT(*) FROM biz_document_line WHERE product_id = ?`,
		`SELECT COUNT(*) FROM md_customer_product_memory WHERE product_id = ?`,
	} {
		var n int64
		if err := s.db.QueryRowContext(ctx, q, id).Scan(&n); err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

// NextProductCode generates the next auto product code (P0001 style).
func (s *Store) NextProductCode(ctx context.Context) (string, error) {
	return s.nextCode(ctx, "md_product", "P", "code", "deleted_at IS NULL")
}

// ProductCodeExists checks whether a product code is taken.
func (s *Store) ProductCodeExists(ctx context.Context, code string, excludeID int64) (bool, error) {
	return s.codeExists(ctx, "md_product", code, excludeID)
}

// InsertProduct inserts a product.
func (s *Store) InsertProduct(ctx context.Context, in ProductInput, code string, enabled bool) (int64, error) {
	now := s.now.Now()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO md_product (code, name, spec, unit, barcode, category, remark, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		code, in.Name, nullStr(in.Spec), in.Unit, nullStr(in.Barcode), nullStr(in.Category), nullStr(in.Remark), enabled, now, now)
	if err != nil {
		if isDup(err) {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateProduct updates a product.
func (s *Store) UpdateProduct(ctx context.Context, id int64, in ProductInput, code string, enabled bool) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE md_product SET code = ?, name = ?, spec = ?, unit = ?, barcode = ?, category = ?, remark = ?, enabled = ?
		WHERE id = ? AND deleted_at IS NULL`,
		code, in.Name, nullStr(in.Spec), in.Unit, nullStr(in.Barcode), nullStr(in.Category), nullStr(in.Remark), enabled, id)
	if err != nil {
		if isDup(err) {
			return ErrDuplicate
		}
		return err
	}
	return nil
}

// SoftDeleteProduct marks a product deleted and disabled.
func (s *Store) SoftDeleteProduct(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE md_product SET deleted_at = ?, enabled = 0 WHERE id = ? AND deleted_at IS NULL`, s.now.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) nextCode(ctx context.Context, table, prefix, col, cond string) (string, error) {
	var maxNum int64
	query := fmt.Sprintf("SELECT COALESCE(MAX(CAST(SUBSTRING(%s, 2) AS UNSIGNED)), 0) FROM %s WHERE %s REGEXP '^%s[0-9]+$' AND %s",
		col, table, col, prefix, cond)
	if err := s.db.QueryRowContext(ctx, query).Scan(&maxNum); err != nil {
		return "", err
	}
	for i := maxNum + 1; i < maxNum+100000; i++ {
		code := fmt.Sprintf("%s%04d", prefix, i)
		var one int
		err := s.db.QueryRowContext(ctx, fmt.Sprintf("SELECT 1 FROM %s WHERE %s = ? AND %s LIMIT 1", table, col, cond), code).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return code, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("masterdata: could not allocate code")
}

func (s *Store) codeExists(ctx context.Context, table, code string, excludeID int64) (bool, error) {
	var one int
	var err error
	if excludeID > 0 {
		err = s.db.QueryRowContext(ctx, fmt.Sprintf("SELECT 1 FROM %s WHERE code = ? AND id <> ? LIMIT 1", table), code, excludeID).Scan(&one)
	} else {
		err = s.db.QueryRowContext(ctx, fmt.Sprintf("SELECT 1 FROM %s WHERE code = ? LIMIT 1", table), code).Scan(&one)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func isDup(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Error 1062") || strings.Contains(msg, "Duplicate entry")
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Memory queries.

const memorySelect = `
SELECT m.id, m.customer_id, c.code, c.name, m.product_id, p.code, p.name, COALESCE(p.spec, ''), COALESCE(p.unit, ''),
       m.last_unit_price, m.last_remark, COALESCE(m.last_doc_id, 0), COALESCE(d.doc_no, ''), m.last_used_at,
       COALESCE(u.display_name, '')
FROM md_customer_product_memory m
JOIN md_customer c ON c.id = m.customer_id
JOIN md_product p ON p.id = m.product_id
LEFT JOIN biz_document d ON d.id = m.last_doc_id
LEFT JOIN sys_user u ON u.id = m.updated_by`

func scanMemory(row interface{ Scan(...any) error }) (*PriceMemoryRow, error) {
	var m PriceMemoryRow
	var price dec.D
	if err := row.Scan(&m.ID, &m.CustomerID, &m.CustomerCode, &m.CustomerName, &m.ProductID, &m.ProductCode,
		&m.ProductName, &m.ProductSpec, &m.ProductUnit, &price, &m.LastRemark, &m.LastDocID, &m.LastDocNo,
		&m.LastUsedAt, &m.UpdatedByName); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	m.LastUnitPrice = price
	return &m, nil
}

// ListMemory returns filtered, paged memory rows.
func (s *Store) ListMemory(ctx context.Context, customerID, productID int64, q string, offset, limit int) ([]PriceMemoryRow, int64, error) {
	where := []string{"1=1"}
	args := []any{}
	if customerID > 0 {
		where = append(where, "m.customer_id = ?")
		args = append(args, customerID)
	}
	if productID > 0 {
		where = append(where, "m.product_id = ?")
		args = append(args, productID)
	}
	if q = strings.TrimSpace(q); q != "" {
		like := "%" + q + "%"
		where = append(where, "(c.code LIKE ? OR c.name LIKE ? OR p.code LIKE ? OR p.name LIKE ? OR p.spec LIKE ? OR m.last_remark LIKE ?)")
		args = append(args, like, like, like, like, like, like)
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM md_customer_product_memory m
		JOIN md_customer c ON c.id = m.customer_id
		JOIN md_product p ON p.id = m.product_id
		WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, memorySelect+` WHERE `+cond+` ORDER BY m.last_used_at DESC, m.id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []PriceMemoryRow{}
	for rows.Next() {
		m, err := scanMemory(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *m)
	}
	return out, total, rows.Err()
}

// GetMemory loads one memory row by id.
func (s *Store) GetMemory(ctx context.Context, id int64) (*PriceMemoryRow, error) {
	return scanMemory(s.db.QueryRowContext(ctx, memorySelect+` WHERE m.id = ?`, id))
}

// ResolveMemory looks up the (customer, product) memory.
func (s *Store) ResolveMemory(ctx context.Context, customerID, productID int64) (*PriceMemoryRow, error) {
	return scanMemory(s.db.QueryRowContext(ctx, memorySelect+` WHERE m.customer_id = ? AND m.product_id = ?`, customerID, productID))
}

// UpdateMemory corrects a memory row manually.
func (s *Store) UpdateMemory(ctx context.Context, id int64, price dec.D, remark string, userID int64) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE md_customer_product_memory SET last_unit_price = ?, last_remark = ?, updated_by = ?, updated_at = ?
		WHERE id = ?`, price, remark, database.NullInt64(userID), s.now.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.GetMemory(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// DeleteMemory deletes one memory row.
func (s *Store) DeleteMemory(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM md_customer_product_memory WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ClearMemory deletes memory rows for a customer (optionally one product).
func (s *Store) ClearMemory(ctx context.Context, customerID, productID int64) (int64, error) {
	var res sql.Result
	var err error
	if productID > 0 {
		res, err = s.db.ExecContext(ctx, `DELETE FROM md_customer_product_memory WHERE customer_id = ? AND product_id = ?`, customerID, productID)
	} else {
		res, err = s.db.ExecContext(ctx, `DELETE FROM md_customer_product_memory WHERE customer_id = ?`, customerID)
	}
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// UpsertMemory writes the latest price/remark for (customer, product) inside
// the caller's transaction.
func (s *Store) UpsertMemory(ctx context.Context, db database.DBTX, up MemoryUpsert) error {
	now := up.At
	if now.IsZero() {
		now = s.now.Now()
	}
	_, err := db.ExecContext(ctx, `
		INSERT INTO md_customer_product_memory
			(customer_id, product_id, last_unit_price, last_remark, last_doc_id, last_used_at, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) AS new
		ON DUPLICATE KEY UPDATE
			last_unit_price = new.last_unit_price,
			last_remark = new.last_remark,
			last_doc_id = new.last_doc_id,
			last_used_at = new.last_used_at,
			updated_by = new.updated_by,
			updated_at = new.updated_at`,
		up.CustomerID, up.ProductID, up.UnitPrice, up.Remark, database.NullInt64(up.DocID),
		now, database.NullInt64(up.UserID), now, now)
	return err
}

var _ = dec.ScalePrice
