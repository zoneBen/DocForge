package clauses

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"docforge/server/internal/core/clock"
)

// ErrNotFound signals a missing clause.
var ErrNotFound = errors.New("clauses: not found")

// ErrDuplicate signals a duplicate clause code.
var ErrDuplicate = errors.New("clauses: duplicate code")

// Store holds clause SQL.
type Store struct {
	db  *sql.DB
	now clock.Clock
}

// NewStore builds the clause store.
func NewStore(db *sql.DB, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, now: now}
}

const clauseSelect = `SELECT id, code, COALESCE(category, ''), title, content, enabled, sort_no, created_at, updated_at FROM doc_clause`

func scanClause(row interface{ Scan(...any) error }) (*ClauseRow, error) {
	var c ClauseRow
	if err := row.Scan(&c.ID, &c.Code, &c.Category, &c.Title, &c.Content, &c.Enabled, &c.SortNo, &c.CreatedAt, &c.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

// ListClauses returns filtered, paged clauses.
func (s *Store) ListClauses(ctx context.Context, q, category string, enabled *bool, offset, limit int) ([]ClauseRow, int64, error) {
	where := []string{"deleted_at IS NULL"}
	args := []any{}
	if q = strings.TrimSpace(q); q != "" {
		like := "%" + q + "%"
		where = append(where, "(code LIKE ? OR title LIKE ? OR content LIKE ? OR category LIKE ?)")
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
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM doc_clause WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, clauseSelect+` WHERE `+cond+` ORDER BY sort_no ASC, id ASC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []ClauseRow{}
	for rows.Next() {
		c, err := scanClause(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *c)
	}
	return out, total, rows.Err()
}

// Categories lists distinct categories currently in use.
func (s *Store) Categories(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT category FROM doc_clause WHERE deleted_at IS NULL AND category IS NOT NULL AND category <> '' ORDER BY category`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetClause loads one clause (non-deleted).
func (s *Store) GetClause(ctx context.Context, id int64) (*ClauseRow, error) {
	return scanClause(s.db.QueryRowContext(ctx, clauseSelect+` WHERE id = ? AND deleted_at IS NULL`, id))
}

// ClauseCodeExists checks code uniqueness among non-deleted rows.
func (s *Store) ClauseCodeExists(ctx context.Context, code string, excludeID int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM doc_clause WHERE code = ? AND id <> ? AND deleted_at IS NULL LIMIT 1`, code, excludeID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// InsertClause inserts a clause and returns its id.
func (s *Store) InsertClause(ctx context.Context, in ClauseInput, code string, enabled bool, sortNo int) (int64, error) {
	now := s.now.Now()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO doc_clause (code, category, title, content, enabled, sort_no, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		code, nullStr(in.Category), in.Title, in.Content, enabled, sortNo, now, now)
	if err != nil {
		if isDup(err) {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateClause updates a clause.
func (s *Store) UpdateClause(ctx context.Context, id int64, in ClauseInput, code string, enabled bool, sortNo int) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE doc_clause SET code = ?, category = ?, title = ?, content = ?, enabled = ?, sort_no = ?
		WHERE id = ? AND deleted_at IS NULL`,
		code, nullStr(in.Category), in.Title, in.Content, enabled, sortNo, id)
	if err != nil {
		if isDup(err) {
			return ErrDuplicate
		}
		return err
	}
	return nil
}

// SoftDeleteClause soft-deletes a clause and removes its binding rows.
func (s *Store) SoftDeleteClause(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE doc_clause SET deleted_at = ?, enabled = 0 WHERE id = ? AND deleted_at IS NULL`, s.now.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM doc_clause_binding WHERE clause_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// bindingSelect joins binding rows with clause data.
const bindingSelect = `
SELECT b.clause_id, c.code, COALESCE(c.category, ''), c.title, c.content, c.enabled, b.seq_no
FROM doc_clause_binding b
JOIN doc_clause c ON c.id = b.clause_id AND c.deleted_at IS NULL
WHERE b.doc_type_id = ? AND b.enabled = 1 AND %s
ORDER BY b.seq_no ASC, b.id ASC`

func (s *Store) queryBindings(ctx context.Context, docTypeID int64, customerID *int64, onlyEnabledClause bool) ([]BindingItem, error) {
	cond := "b.customer_id IS NULL"
	args := []any{docTypeID}
	if customerID != nil {
		cond = "b.customer_id = ?"
		args = append(args, *customerID)
	}
	if onlyEnabledClause {
		cond += " AND c.enabled = 1"
	}
	rows, err := s.db.QueryContext(ctx, strings.Replace(bindingSelect, "%s", cond, 1), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBindingItems(rows)
}

func scanBindingItems(rows *sql.Rows) ([]BindingItem, error) {
	out := []BindingItem{}
	for rows.Next() {
		var it BindingItem
		var clauseID int64
		if err := rows.Scan(&clauseID, &it.Code, &it.Category, &it.Title, &it.Content, &it.Enabled, &it.SeqNo); err != nil {
			return nil, err
		}
		it.ClauseID = strconv.FormatInt(clauseID, 10)
		out = append(out, it)
	}
	return out, rows.Err()
}

// OwnBindings returns the configured rows of one group (including disabled clauses).
func (s *Store) OwnBindings(ctx context.Context, docTypeID int64, customerID *int64) ([]BindingItem, error) {
	return s.queryBindings(ctx, docTypeID, customerID, false)
}

// EffectiveBindings resolves what a document should use (customer group wins
// when it has at least one enabled row with an enabled clause; otherwise default).
func (s *Store) EffectiveBindings(ctx context.Context, docTypeID, customerID int64) (items []BindingItem, inherited bool, err error) {
	if customerID > 0 {
		items, err = s.queryBindings(ctx, docTypeID, &customerID, true)
		if err != nil {
			return nil, false, err
		}
		if len(items) > 0 {
			return items, false, nil
		}
	}
	items, err = s.queryBindings(ctx, docTypeID, nil, true)
	if err != nil {
		return nil, false, err
	}
	return items, customerID > 0, nil
}

// ReplaceBindings replaces a group's rows in one transaction.
func (s *Store) ReplaceBindings(ctx context.Context, docTypeID int64, customerID *int64, clauseIDs []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var delErr error
	if customerID != nil {
		_, delErr = tx.ExecContext(ctx, `DELETE FROM doc_clause_binding WHERE doc_type_id = ? AND customer_id = ?`, docTypeID, *customerID)
	} else {
		_, delErr = tx.ExecContext(ctx, `DELETE FROM doc_clause_binding WHERE doc_type_id = ? AND customer_id IS NULL`, docTypeID)
	}
	if delErr != nil {
		return delErr
	}
	now := s.now.Now()
	for i, cid := range clauseIDs {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO doc_clause_binding (doc_type_id, customer_id, clause_id, seq_no, enabled, created_at, updated_at)
			VALUES (?, ?, ?, ?, 1, ?, ?)`,
			docTypeID, nullID64(customerID), cid, i+1, now, now)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CopyDefaultBindings copies the default group of docTypeID to the customer.
func (s *Store) CopyDefaultBindings(ctx context.Context, docTypeID, customerID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM doc_clause_binding WHERE doc_type_id = ? AND customer_id = ?`, docTypeID, customerID); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT b.clause_id, b.seq_no FROM doc_clause_binding b
		JOIN doc_clause c ON c.id = b.clause_id AND c.deleted_at IS NULL
		WHERE b.doc_type_id = ? AND b.customer_id IS NULL AND b.enabled = 1
		ORDER BY b.seq_no ASC, b.id ASC`, docTypeID)
	if err != nil {
		return err
	}
	type pair struct {
		id    int64
		seqNo int
	}
	pairs := []pair{}
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.id, &p.seqNo); err != nil {
			rows.Close()
			return err
		}
		pairs = append(pairs, p)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	now := s.now.Now()
	for i, p := range pairs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO doc_clause_binding (doc_type_id, customer_id, clause_id, seq_no, enabled, created_at, updated_at)
			VALUES (?, ?, ?, ?, 1, ?, ?)`, docTypeID, customerID, p.id, i+1, now, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ResolveFor implements the document default clause resolution. It returns
// only enabled clauses (enabled binding + enabled clause + not deleted).
func (s *Store) ResolveFor(ctx context.Context, docTypeID, customerID int64) ([]ResolvedClause, error) {
	items, _, err := s.EffectiveBindings(ctx, docTypeID, customerID)
	if err != nil {
		return nil, err
	}
	out := make([]ResolvedClause, 0, len(items))
	for _, it := range items {
		var cid int64
		cid, _ = strconv.ParseInt(it.ClauseID, 10, 64)
		var clauseIDPtr *int64
		if cid > 0 {
			c := cid
			clauseIDPtr = &c
		}
		out = append(out, ResolvedClause{ClauseID: clauseIDPtr, Title: it.Title, Content: it.Content})
	}
	return out, nil
}

// DocTypeExists checks a doc type row exists (not deleted).
func (s *Store) DocTypeExists(ctx context.Context, id int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM doc_type WHERE id = ? AND deleted_at IS NULL`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// CustomerExists checks a customer row exists (not deleted).
func (s *Store) CustomerExists(ctx context.Context, id int64) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM md_customer WHERE id = ? AND deleted_at IS NULL`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// ExistingClauseIDs filters ids to existing non-deleted clause rows with their enabled flag.
func (s *Store) ExistingClauses(ctx context.Context, ids []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, enabled FROM doc_clause WHERE deleted_at IS NULL AND id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var enabled bool
		if err := rows.Scan(&id, &enabled); err != nil {
			return nil, err
		}
		out[id] = enabled
	}
	return out, rows.Err()
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullID64(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func isDup(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Error 1062") || strings.Contains(msg, "Duplicate entry")
}
