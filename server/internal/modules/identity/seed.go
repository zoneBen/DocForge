package identity

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"docforge/server/internal/core/authx"
)

// DefaultAdminUsername is the seeded administrator account.
const DefaultAdminUsername = "admin"

// DefaultAdminPassword is used when no explicit bootstrap password is provided.
// The account is flagged must_change_password in that case.
const DefaultAdminPassword = "Admin@12345"

// Seed ensures the default administrator exists. It is idempotent and runs on
// every startup. When adminPassword is non-empty it is used for a newly
// created admin and the must-change flag is cleared.
func Seed(ctx context.Context, db *sql.DB, logger *slog.Logger, adminPassword string) error {
	if db == nil {
		return nil
	}
	var id int64
	err := db.QueryRowContext(ctx, `SELECT id FROM sys_user WHERE username = ?`, DefaultAdminUsername).Scan(&id)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	pw := adminPassword
	mustChange := adminPassword == ""
	if pw == "" {
		pw = DefaultAdminPassword
	}
	hash, err := authx.HashPassword(pw)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO sys_user (username, display_name, password_hash, role, enabled, must_change_password)
		VALUES (?, ?, ?, ?, 1, ?)`,
		DefaultAdminUsername, "系统管理员", hash, authx.RoleAdmin, mustChange)
	if err != nil {
		return err
	}
	if logger != nil {
		logger.Info("seeded default admin user", "username", DefaultAdminUsername, "must_change_password", mustChange)
	}
	return nil
}
