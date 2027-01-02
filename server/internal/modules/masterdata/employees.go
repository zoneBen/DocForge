package masterdata

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/audit"
)

// EmployeeRoles lists the suggested roles for company employees.
var EmployeeRoles = []string{"销售", "仓库", "老板", "财务", "采购", "行政", "其他"}

// EmployeeDTO is the API representation of a company (our side) employee.
type EmployeeDTO struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Phone     string `json:"phone"`
	Remark    string `json:"remark"`
	Enabled   bool   `json:"enabled"`
	SortNo    int    `json:"sort_no"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// EmployeeInput is the create/update payload for an employee.
type EmployeeInput struct {
	Code    string `json:"code,omitempty"`
	Name    string `json:"name,omitempty"`
	Role    string `json:"role,omitempty"`
	Phone   string `json:"phone,omitempty"`
	Remark  string `json:"remark,omitempty"`
	Enabled *bool  `json:"enabled,omitempty"`
	SortNo  *int   `json:"sort_no,omitempty"`
}

// CustomerEmployeeDTO is the API representation of a customer-side employee/contact.
type CustomerEmployeeDTO struct {
	ID         string `json:"id"`
	CustomerID string `json:"customer_id"`
	Name       string `json:"name"`
	Role       string `json:"role"`
	Phone      string `json:"phone"`
	Email      string `json:"email"`
	Remark     string `json:"remark"`
	IsPrimary  bool   `json:"is_primary"`
	Enabled    bool   `json:"enabled"`
	SortNo     int    `json:"sort_no"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// CustomerEmployeeInput is the create/update payload for a customer employee.
type CustomerEmployeeInput struct {
	Name      string `json:"name,omitempty"`
	Role      string `json:"role,omitempty"`
	Phone     string `json:"phone,omitempty"`
	Email     string `json:"email,omitempty"`
	Remark    string `json:"remark,omitempty"`
	IsPrimary *bool  `json:"is_primary,omitempty"`
	Enabled   *bool  `json:"enabled,omitempty"`
	SortNo    *int   `json:"sort_no,omitempty"`
}

type employeeRow struct {
	ID        int64
	Code      string
	Name      string
	Role      string
	Phone     string
	Remark    string
	Enabled   bool
	SortNo    int
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (r employeeRow) toDTO() EmployeeDTO {
	return EmployeeDTO{
		ID: itoa(r.ID), Code: r.Code, Name: r.Name, Role: r.Role, Phone: r.Phone, Remark: r.Remark,
		Enabled: r.Enabled, SortNo: r.SortNo,
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

type customerEmployeeRow struct {
	ID         int64
	CustomerID int64
	Name       string
	Role       string
	Phone      string
	Email      string
	Remark     string
	IsPrimary  bool
	Enabled    bool
	SortNo     int
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (r customerEmployeeRow) toDTO() CustomerEmployeeDTO {
	return CustomerEmployeeDTO{
		ID: itoa(r.ID), CustomerID: itoa(r.CustomerID), Name: r.Name, Role: r.Role, Phone: r.Phone,
		Email: r.Email, Remark: r.Remark, IsPrimary: r.IsPrimary, Enabled: r.Enabled, SortNo: r.SortNo,
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// ---- store: company employees ----

const employeeSelect = `SELECT id, code, name, role, COALESCE(phone, ''), COALESCE(remark, ''), enabled, sort_no, created_at, updated_at FROM md_employee`

func scanEmployee(row interface{ Scan(...any) error }) (*employeeRow, error) {
	var e employeeRow
	if err := row.Scan(&e.ID, &e.Code, &e.Name, &e.Role, &e.Phone, &e.Remark, &e.Enabled, &e.SortNo, &e.CreatedAt, &e.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &e, nil
}

// ListEmployees returns filtered paged employees.
func (s *Store) ListEmployees(ctx context.Context, q, role string, enabled *bool, offset, limit int) ([]employeeRow, int64, error) {
	where := []string{"deleted_at IS NULL"}
	args := []any{}
	if q = strings.TrimSpace(q); q != "" {
		like := "%" + q + "%"
		where = append(where, "(code LIKE ? OR name LIKE ? OR phone LIKE ? OR remark LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if role = strings.TrimSpace(role); role != "" {
		where = append(where, "role = ?")
		args = append(args, role)
	}
	if enabled != nil {
		where = append(where, "enabled = ?")
		args = append(args, *enabled)
	}
	cond := strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM md_employee WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, employeeSelect+` WHERE `+cond+` ORDER BY sort_no ASC, id ASC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []employeeRow{}
	for rows.Next() {
		e, err := scanEmployee(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *e)
	}
	return out, total, rows.Err()
}

// GetEmployee loads one employee.
func (s *Store) GetEmployee(ctx context.Context, id int64) (*employeeRow, error) {
	return scanEmployee(s.db.QueryRowContext(ctx, employeeSelect+` WHERE id = ? AND deleted_at IS NULL`, id))
}

// NextEmployeeCode generates the next employee code (E0001 style).
func (s *Store) NextEmployeeCode(ctx context.Context) (string, error) {
	return s.nextCode(ctx, "md_employee", "E", "code", "deleted_at IS NULL")
}

// EmployeeCodeExists checks code uniqueness.
func (s *Store) EmployeeCodeExists(ctx context.Context, code string, excludeID int64) (bool, error) {
	return s.codeExists(ctx, "md_employee", code, excludeID)
}

// InsertEmployee inserts an employee.
func (s *Store) InsertEmployee(ctx context.Context, in EmployeeInput, code string, enabled bool, sortNo int) (int64, error) {
	now := s.now.Now()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO md_employee (code, name, role, phone, remark, enabled, sort_no, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		code, in.Name, in.Role, nullStr(in.Phone), nullStr(in.Remark), enabled, sortNo, now, now)
	if err != nil {
		if isDup(err) {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateEmployee updates an employee.
func (s *Store) UpdateEmployee(ctx context.Context, id int64, in EmployeeInput, code string, enabled bool, sortNo int) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE md_employee SET code = ?, name = ?, role = ?, phone = ?, remark = ?, enabled = ?, sort_no = ?
		WHERE id = ? AND deleted_at IS NULL`,
		code, in.Name, in.Role, nullStr(in.Phone), nullStr(in.Remark), enabled, sortNo, id)
	if err != nil {
		if isDup(err) {
			return ErrDuplicate
		}
		return err
	}
	return nil
}

// SoftDeleteEmployee soft-deletes an employee.
func (s *Store) SoftDeleteEmployee(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE md_employee SET deleted_at = ?, enabled = 0 WHERE id = ? AND deleted_at IS NULL`, s.now.Now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return s.ensureLiveEmployee(ctx, s.db, id)
	}
	return nil
}

// ensureLiveEmployee returns ErrNotFound unless the employee exists and is not
// deleted. MySQL reports 0 affected rows for no-op updates, so callers use this
// to tell "nothing changed" apart from "row missing".
func (s *Store) ensureLiveEmployee(ctx context.Context, q queryRower, id int64) error {
	var one int
	if err := q.QueryRowContext(ctx, `SELECT 1 FROM md_employee WHERE id = ? AND deleted_at IS NULL`, id).Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func ensureLiveCustomerEmployeeTx(ctx context.Context, tx *sql.Tx, id int64) error {
	var one int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM md_customer_employee WHERE id = ? AND deleted_at IS NULL`, id).Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// ---- store: customer employees ----

const customerEmployeeSelect = `SELECT id, customer_id, name, COALESCE(role, ''), COALESCE(phone, ''), COALESCE(email, ''), COALESCE(remark, ''), is_primary, enabled, sort_no, created_at, updated_at FROM md_customer_employee`

func scanCustomerEmployee(row interface{ Scan(...any) error }) (*customerEmployeeRow, error) {
	var e customerEmployeeRow
	if err := row.Scan(&e.ID, &e.CustomerID, &e.Name, &e.Role, &e.Phone, &e.Email, &e.Remark, &e.IsPrimary, &e.Enabled, &e.SortNo, &e.CreatedAt, &e.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &e, nil
}

// ListCustomerEmployees returns the employees/contacts of one customer.
func (s *Store) ListCustomerEmployees(ctx context.Context, customerID int64) ([]customerEmployeeRow, error) {
	rows, err := s.db.QueryContext(ctx, customerEmployeeSelect+` WHERE customer_id = ? AND deleted_at IS NULL ORDER BY is_primary DESC, sort_no ASC, id ASC`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []customerEmployeeRow{}
	for rows.Next() {
		e, err := scanCustomerEmployee(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, rows.Err()
}

// GetCustomerEmployee loads one customer employee.
func (s *Store) GetCustomerEmployee(ctx context.Context, id int64) (*customerEmployeeRow, error) {
	return scanCustomerEmployee(s.db.QueryRowContext(ctx, customerEmployeeSelect+` WHERE id = ? AND deleted_at IS NULL`, id))
}

// CustomerEmployeeCount counts live employees of a customer.
func (s *Store) CustomerEmployeeCount(ctx context.Context, customerID int64) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM md_customer_employee WHERE customer_id = ? AND deleted_at IS NULL`, customerID).Scan(&n)
	return n, err
}

// InsertCustomerEmployee inserts a customer employee; when primary is true,
// other employees of the customer lose the primary flag in the same tx.
func (s *Store) InsertCustomerEmployee(ctx context.Context, customerID int64, in CustomerEmployeeInput, primary, enabled bool, sortNo int) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now.Now()
	if primary {
		if _, err := tx.ExecContext(ctx, `UPDATE md_customer_employee SET is_primary = 0 WHERE customer_id = ? AND is_primary = 1`, customerID); err != nil {
			return 0, err
		}
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO md_customer_employee (customer_id, name, role, phone, email, remark, is_primary, enabled, sort_no, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		customerID, in.Name, nullStr(in.Role), nullStr(in.Phone), nullStr(in.Email), nullStr(in.Remark), primary, enabled, sortNo, now, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateCustomerEmployee updates a customer employee.
func (s *Store) UpdateCustomerEmployee(ctx context.Context, row *customerEmployeeRow, in CustomerEmployeeInput, primary, enabled bool, sortNo int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if primary {
		if _, err := tx.ExecContext(ctx, `UPDATE md_customer_employee SET is_primary = 0 WHERE customer_id = ? AND is_primary = 1 AND id <> ?`, row.CustomerID, row.ID); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE md_customer_employee SET name = ?, role = ?, phone = ?, email = ?, remark = ?, is_primary = ?, enabled = ?, sort_no = ?
		WHERE id = ? AND deleted_at IS NULL`,
		in.Name, nullStr(in.Role), nullStr(in.Phone), nullStr(in.Email), nullStr(in.Remark), primary, enabled, sortNo, row.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if err := ensureLiveCustomerEmployeeTx(ctx, tx, row.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SoftDeleteCustomerEmployee deletes a customer employee and promotes another
// employee to primary when the deleted row was primary.
func (s *Store) SoftDeleteCustomerEmployee(ctx context.Context, row *customerEmployeeRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE md_customer_employee SET deleted_at = ?, enabled = 0, is_primary = 0 WHERE id = ? AND deleted_at IS NULL`, s.now.Now(), row.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if err := ensureLiveCustomerEmployeeTx(ctx, tx, row.ID); err != nil {
			return err
		}
	}
	if row.IsPrimary {
		if _, err := tx.ExecContext(ctx, `
			UPDATE md_customer_employee SET is_primary = 1
			WHERE customer_id = ? AND deleted_at IS NULL AND enabled = 1
			ORDER BY sort_no ASC, id ASC LIMIT 1`, row.CustomerID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---- service ----

func validateEmployeeInput(in *EmployeeInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return apperr.ValidationField("name", "员工姓名不能为空")
	}
	fields := []struct {
		key, label string
		ptr        *string
		max        int
	}{
		{"code", "员工编码", &in.Code, 64},
		{"name", "员工姓名", &in.Name, 128},
		{"role", "角色", &in.Role, 32},
		{"phone", "联系电话", &in.Phone, 64},
		{"remark", "备注", &in.Remark, 500},
	}
	for _, f := range fields {
		*f.ptr = strings.TrimSpace(*f.ptr)
		if utf8.RuneCountInString(*f.ptr) > f.max {
			return apperr.ValidationField(f.key, f.label+"超过长度限制")
		}
	}
	if in.Role == "" {
		in.Role = "销售"
	}
	return nil
}

// ListEmployees returns paged employees.
func (s *Service) ListEmployees(ctx context.Context, q, role string, enabled *bool, offset, limit int) ([]EmployeeDTO, int64, error) {
	rows, total, err := s.store.ListEmployees(ctx, q, role, enabled, offset, limit)
	if err != nil {
		return nil, 0, apperr.Internal("查询员工失败").WithCause(err)
	}
	out := make([]EmployeeDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDTO())
	}
	return out, total, nil
}

// GetEmployee loads one employee.
func (s *Service) GetEmployee(ctx context.Context, id int64) (*EmployeeDTO, error) {
	row, err := s.store.GetEmployee(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("员工不存在")
		}
		return nil, apperr.Internal("查询员工失败").WithCause(err)
	}
	dto := row.toDTO()
	return &dto, nil
}

// CreateEmployee creates an employee.
func (s *Service) CreateEmployee(ctx context.Context, in EmployeeInput) (*EmployeeDTO, error) {
	if err := validateEmployeeInput(&in); err != nil {
		return nil, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	sortNo := 100
	if in.SortNo != nil {
		sortNo = *in.SortNo
	}
	code := in.Code
	if code == "" {
		next, err := s.store.NextEmployeeCode(ctx)
		if err != nil {
			return nil, apperr.Internal("生成员工编码失败").WithCause(err)
		}
		code = next
	} else if exists, err := s.store.EmployeeCodeExists(ctx, code, 0); err != nil {
		return nil, apperr.Internal("校验员工编码失败").WithCause(err)
	} else if exists {
		return nil, apperr.Conflict("员工编码已存在").WithField("code", "员工编码已存在")
	}
	id, err := s.store.InsertEmployee(ctx, in, code, enabled, sortNo)
	if err != nil {
		if errors.Is(err, ErrDuplicate) {
			return nil, apperr.Conflict("员工编码已存在").WithField("code", "员工编码已存在")
		}
		return nil, apperr.Internal("创建员工失败").WithCause(err)
	}
	dto, err := s.GetEmployee(ctx, id)
	if err != nil {
		return nil, err
	}
	s.writeAudit(ctx, audit.ActionCreate, "md_employee", dto.ID, map[string]any{"code": dto.Code, "name": dto.Name, "role": dto.Role})
	return dto, nil
}

// UpdateEmployee updates an employee.
func (s *Service) UpdateEmployee(ctx context.Context, id int64, in EmployeeInput) (*EmployeeDTO, error) {
	existing, err := s.store.GetEmployee(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("员工不存在")
		}
		return nil, apperr.Internal("查询员工失败").WithCause(err)
	}
	if err := validateEmployeeInput(&in); err != nil {
		return nil, err
	}
	enabled := existing.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	sortNo := existing.SortNo
	if in.SortNo != nil {
		sortNo = *in.SortNo
	}
	code := in.Code
	if code == "" {
		code = existing.Code
	}
	if code != existing.Code {
		if exists, err := s.store.EmployeeCodeExists(ctx, code, id); err != nil {
			return nil, apperr.Internal("校验员工编码失败").WithCause(err)
		} else if exists {
			return nil, apperr.Conflict("员工编码已存在").WithField("code", "员工编码已存在")
		}
	}
	if err := s.store.UpdateEmployee(ctx, id, in, code, enabled, sortNo); err != nil {
		if errors.Is(err, ErrDuplicate) {
			return nil, apperr.Conflict("员工编码已存在").WithField("code", "员工编码已存在")
		}
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("员工不存在")
		}
		return nil, apperr.Internal("更新员工失败").WithCause(err)
	}
	dto, err := s.GetEmployee(ctx, id)
	if err != nil {
		return nil, err
	}
	s.writeAudit(ctx, audit.ActionUpdate, "md_employee", dto.ID, map[string]any{"code": dto.Code, "name": dto.Name, "role": dto.Role, "enabled": dto.Enabled})
	return dto, nil
}

// DeleteEmployee soft-deletes an employee (documents keep their snapshot).
func (s *Service) DeleteEmployee(ctx context.Context, id int64) error {
	if err := s.store.SoftDeleteEmployee(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("员工不存在")
		}
		return apperr.Internal("删除员工失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionDelete, "md_employee", itoa(id), nil)
	return nil
}

func validateCustomerEmployeeInput(in *CustomerEmployeeInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return apperr.ValidationField("name", "联系人姓名不能为空")
	}
	fields := []struct {
		key, label string
		ptr        *string
		max        int
	}{
		{"name", "联系人姓名", &in.Name, 64},
		{"role", "角色", &in.Role, 32},
		{"phone", "联系电话", &in.Phone, 64},
		{"email", "邮箱", &in.Email, 128},
		{"remark", "备注", &in.Remark, 500},
	}
	for _, f := range fields {
		*f.ptr = strings.TrimSpace(*f.ptr)
		if utf8.RuneCountInString(*f.ptr) > f.max {
			return apperr.ValidationField(f.key, f.label+"超过长度限制")
		}
	}
	return nil
}

// ListCustomerEmployees returns the employees/contacts of a customer.
func (s *Service) ListCustomerEmployees(ctx context.Context, customerID int64) ([]CustomerEmployeeDTO, error) {
	if _, err := s.store.GetCustomer(ctx, customerID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("客户不存在")
		}
		return nil, apperr.Internal("查询客户失败").WithCause(err)
	}
	rows, err := s.store.ListCustomerEmployees(ctx, customerID)
	if err != nil {
		return nil, apperr.Internal("查询客户联系人失败").WithCause(err)
	}
	out := make([]CustomerEmployeeDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDTO())
	}
	return out, nil
}

// GetCustomerEmployee loads one customer employee.
func (s *Service) GetCustomerEmployee(ctx context.Context, id int64) (*CustomerEmployeeDTO, error) {
	row, err := s.store.GetCustomerEmployee(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("客户联系人不存在")
		}
		return nil, apperr.Internal("查询客户联系人失败").WithCause(err)
	}
	dto := row.toDTO()
	return &dto, nil
}

// CreateCustomerEmployee creates a customer employee/contact.
func (s *Service) CreateCustomerEmployee(ctx context.Context, customerID int64, in CustomerEmployeeInput) (*CustomerEmployeeDTO, error) {
	if _, err := s.store.GetCustomer(ctx, customerID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("客户不存在")
		}
		return nil, apperr.Internal("查询客户失败").WithCause(err)
	}
	if err := validateCustomerEmployeeInput(&in); err != nil {
		return nil, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	primary := in.IsPrimary != nil && *in.IsPrimary
	if !primary {
		if n, err := s.store.CustomerEmployeeCount(ctx, customerID); err == nil && n == 0 {
			primary = true // first contact becomes primary
		}
	}
	sortNo := 100
	if in.SortNo != nil {
		sortNo = *in.SortNo
	}
	id, err := s.store.InsertCustomerEmployee(ctx, customerID, in, primary, enabled, sortNo)
	if err != nil {
		return nil, apperr.Internal("创建客户联系人失败").WithCause(err)
	}
	dto, err := s.GetCustomerEmployee(ctx, id)
	if err != nil {
		return nil, err
	}
	s.writeAudit(ctx, audit.ActionCreate, "md_customer_employee", dto.ID, map[string]any{"customer_id": customerID, "name": dto.Name, "role": dto.Role})
	return dto, nil
}

// UpdateCustomerEmployee updates a customer employee/contact.
func (s *Service) UpdateCustomerEmployee(ctx context.Context, id int64, in CustomerEmployeeInput) (*CustomerEmployeeDTO, error) {
	existing, err := s.store.GetCustomerEmployee(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("客户联系人不存在")
		}
		return nil, apperr.Internal("查询客户联系人失败").WithCause(err)
	}
	if err := validateCustomerEmployeeInput(&in); err != nil {
		return nil, err
	}
	enabled := existing.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	primary := existing.IsPrimary
	if in.IsPrimary != nil {
		primary = *in.IsPrimary
	}
	sortNo := existing.SortNo
	if in.SortNo != nil {
		sortNo = *in.SortNo
	}
	if err := s.store.UpdateCustomerEmployee(ctx, existing, in, primary, enabled, sortNo); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("客户联系人不存在")
		}
		return nil, apperr.Internal("更新客户联系人失败").WithCause(err)
	}
	dto, err := s.GetCustomerEmployee(ctx, id)
	if err != nil {
		return nil, err
	}
	s.writeAudit(ctx, audit.ActionUpdate, "md_customer_employee", dto.ID, map[string]any{"customer_id": existing.CustomerID, "name": dto.Name, "role": dto.Role, "is_primary": dto.IsPrimary})
	return dto, nil
}

// DeleteCustomerEmployee deletes a customer employee/contact.
func (s *Service) DeleteCustomerEmployee(ctx context.Context, id int64) error {
	existing, err := s.store.GetCustomerEmployee(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("客户联系人不存在")
		}
		return apperr.Internal("查询客户联系人失败").WithCause(err)
	}
	if err := s.store.SoftDeleteCustomerEmployee(ctx, existing); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("客户联系人不存在")
		}
		return apperr.Internal("删除客户联系人失败").WithCause(err)
	}
	s.writeAudit(ctx, audit.ActionDelete, "md_customer_employee", itoa(id), map[string]any{"customer_id": existing.CustomerID})
	return nil
}

// EmployeeExists checks an employee exists (used by documents).
func (s *Service) EmployeeExists(ctx context.Context, id int64) (bool, error) {
	_, err := s.store.GetEmployee(ctx, id)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return false, err
}
