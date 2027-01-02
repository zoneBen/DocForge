package documents

import (
	"context"
	"database/sql"
	"errors"
)

// employeeLite is a minimal company employee row used by document snapshots.
type employeeLite struct {
	ID      int64
	Name    string
	Role    string
	Phone   string
	Enabled bool
}

// GetEmployeeLite loads a company employee (md_employee).
func (s *Store) GetEmployeeLite(ctx context.Context, id int64) (*employeeLite, error) {
	var e employeeLite
	err := s.db.QueryRowContext(ctx, `SELECT id, name, COALESCE(role, ''), COALESCE(phone, ''), enabled FROM md_employee WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&e.ID, &e.Name, &e.Role, &e.Phone, &e.Enabled)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &e, nil
}

// customerEmployeeLite is a minimal customer contact/employee row.
type customerEmployeeLite struct {
	ID         int64
	CustomerID int64
	Name       string
	Role       string
	Phone      string
	Email      string
	IsPrimary  bool
	Enabled    bool
}

// GetCustomerEmployeeLite loads a customer employee/contact.
func (s *Store) GetCustomerEmployeeLite(ctx context.Context, id int64) (*customerEmployeeLite, error) {
	var e customerEmployeeLite
	err := s.db.QueryRowContext(ctx, `
		SELECT id, customer_id, name, COALESCE(role, ''), COALESCE(phone, ''), COALESCE(email, ''), is_primary, enabled
		FROM md_customer_employee WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&e.ID, &e.CustomerID, &e.Name, &e.Role, &e.Phone, &e.Email, &e.IsPrimary, &e.Enabled)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &e, nil
}

// ListCustomerEmployeesLite returns the live contacts of a customer ordered by primary first.
func (s *Store) ListCustomerEmployeesLite(ctx context.Context, customerID int64) ([]customerEmployeeLite, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, customer_id, name, COALESCE(role, ''), COALESCE(phone, ''), COALESCE(email, ''), is_primary, enabled
		FROM md_customer_employee WHERE customer_id = ? AND deleted_at IS NULL
		ORDER BY is_primary DESC, sort_no ASC, id ASC`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []customerEmployeeLite{}
	for rows.Next() {
		var e customerEmployeeLite
		if err := rows.Scan(&e.ID, &e.CustomerID, &e.Name, &e.Role, &e.Phone, &e.Email, &e.IsPrimary, &e.Enabled); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
