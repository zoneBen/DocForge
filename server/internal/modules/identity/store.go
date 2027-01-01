package identity

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"docforge/server/internal/core/clock"
)

// ErrNotFound is returned when a user or token row does not exist.
var ErrNotFound = errors.New("identity: not found")

// ErrDuplicateUsername is returned when the username is already taken.
var ErrDuplicateUsername = errors.New("identity: duplicate username")

// Store holds identity SQL.
type Store struct {
	db  *sql.DB
	now clock.Clock
}

// NewStore builds the identity store.
func NewStore(db *sql.DB, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, now: now}
}

func scanUser(row interface{ Scan(dest ...any) error }) (*User, error) {
	var u User
	var last sql.NullTime
	var created time.Time
	if err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role,
		&u.Enabled, &u.MustChangePassword, &last, &created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if last.Valid {
		t := last.Time
		u.LastLoginAt = &t
	}
	u.CreatedAt = created
	return &u, nil
}

const userCols = `id, username, display_name, password_hash, role, enabled, must_change_password, last_login_at, created_at`

// FindUserByUsername loads a user by username.
func (s *Store) FindUserByUsername(ctx context.Context, username string) (*User, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM sys_user WHERE username = ?`, username)
	return scanUser(row)
}

// FindUserByID loads a user by id.
func (s *Store) FindUserByID(ctx context.Context, id int64) (*User, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM sys_user WHERE id = ?`, id)
	return scanUser(row)
}

// InsertRefreshToken stores a refresh token row.
func (s *Store) InsertRefreshToken(ctx context.Context, r RefreshTokenRow) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sys_refresh_token (user_id, token_hash, device_id, device_name, ip, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		r.UserID, r.TokenHash, r.DeviceID, r.DeviceName, r.IP, r.ExpiresAt, s.now.Now())
	return err
}

// FindRefreshToken loads a refresh token row by hash.
func (s *Store) FindRefreshToken(ctx context.Context, hash string) (*RefreshTokenRow, error) {
	var r RefreshTokenRow
	var revoked sql.NullTime
	err := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, token_hash, device_id, device_name, ip, expires_at, revoked_at, created_at
		FROM sys_refresh_token WHERE token_hash = ?`, hash).
		Scan(&r.ID, &r.UserID, &r.TokenHash, &r.DeviceID, &r.DeviceName, &r.IP, &r.ExpiresAt, &revoked, &r.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if revoked.Valid {
		t := revoked.Time
		r.RevokedAt = &t
	}
	return &r, nil
}

// RotateRefresh revokes oldID (only if still active) and inserts the new row atomically.
func (s *Store) RotateRefresh(ctx context.Context, oldID int64, next RefreshTokenRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE sys_refresh_token SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, s.now.Now(), oldID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_refresh_token (user_id, token_hash, device_id, device_name, ip, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		next.UserID, next.TokenHash, next.DeviceID, next.DeviceName, next.IP, next.ExpiresAt, s.now.Now()); err != nil {
		return err
	}
	return tx.Commit()
}

// RevokeRefreshByHash revokes one token (missing tokens are ignored).
func (s *Store) RevokeRefreshByHash(ctx context.Context, hash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sys_refresh_token SET revoked_at = ? WHERE token_hash = ? AND revoked_at IS NULL`, s.now.Now(), hash)
	return err
}

// RevokeAllForUser revokes every active refresh token of a user.
func (s *Store) RevokeAllForUser(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sys_refresh_token SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, s.now.Now(), userID)
	return err
}

// TouchLastLogin updates last_login_at.
func (s *Store) TouchLastLogin(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sys_user SET last_login_at = ? WHERE id = ?`, s.now.Now(), userID)
	return err
}

// ListUsers returns users matching q with pagination.
func (s *Store) ListUsers(ctx context.Context, q string, offset, limit int) ([]User, int64, error) {
	where := "1=1"
	args := []any{}
	if q = strings.TrimSpace(q); q != "" {
		like := "%" + q + "%"
		where = "(username LIKE ? OR display_name LIKE ?)"
		args = append(args, like, like)
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_user WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT `+userCols+` FROM sys_user WHERE `+where+` ORDER BY id ASC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *u)
	}
	return out, total, rows.Err()
}

// CreateUser inserts a user row.
func (s *Store) CreateUser(ctx context.Context, u User) (int64, error) {
	now := s.now.Now()
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO sys_user (username, display_name, password_hash, role, enabled, must_change_password, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		u.Username, u.DisplayName, u.PasswordHash, u.Role, u.Enabled, u.MustChangePassword, now, now)
	if err != nil {
		if isDuplicateErr(err) {
			return 0, ErrDuplicateUsername
		}
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateUser updates display_name, role, enabled, must_change_password.
func (s *Store) UpdateUser(ctx context.Context, id int64, in UpdateUserInput) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE sys_user SET display_name = ?, role = ?, enabled = ?, must_change_password = COALESCE(?, must_change_password)
		WHERE id = ?`,
		in.DisplayName, in.Role, in.Enabled, in.MustChangePassword, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		if _, err := s.FindUserByID(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// UpdatePasswordSelf sets a new password hash without revoking sessions.
func (s *Store) UpdatePasswordSelf(ctx context.Context, id int64, hash string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE sys_user SET password_hash = ?, must_change_password = 0 WHERE id = ?`, hash, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// CountEnabledAdmins counts enabled ADMIN users.
func (s *Store) CountEnabledAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_user WHERE role = 'ADMIN' AND enabled = 1`).Scan(&n)
	return n, err
}

// UpdatePassword sets a new password hash and must_change_password flag.
func (s *Store) UpdatePassword(ctx context.Context, id int64, hash string, mustChange bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE sys_user SET password_hash = ?, must_change_password = ? WHERE id = ?`, hash, mustChange, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sys_refresh_token SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, s.now.Now(), id); err != nil {
		return err
	}
	return tx.Commit()
}

func isDuplicateErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Error 1062") || strings.Contains(msg, "Duplicate entry")
}
