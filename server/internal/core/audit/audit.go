// Package audit writes sys_audit_log rows inside the caller's transaction so
// audit records commit or roll back together with the business change.
package audit

import (
	"context"
	"encoding/json"
	"strings"

	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/clock"
	"docforge/server/internal/core/database"
	"docforge/server/internal/core/logging"
)

// Audit actions.
const (
	ActionCreate             = "CREATE"
	ActionUpdate             = "UPDATE"
	ActionDelete             = "DELETE"
	ActionConfirm            = "CONFIRM"
	ActionVoid               = "VOID"
	ActionVoidDoc            = "VOID"
	ActionDuplicate          = "DUPLICATE"
	ActionPrint              = "PRINT"
	ActionRender             = "RENDER"
	ActionTemplateSave       = "TEMPLATE_SAVE"
	ActionTemplatePublish    = "TEMPLATE_PUBLISH"
	ActionTemplateRestore    = "TEMPLATE_RESTORE"
	ActionBindingUpdate      = "BINDING_UPDATE"
	ActionSaveDefaultClauses = "SAVE_DEFAULT_CLAUSES"
	ActionBackup             = "BACKUP"
	ActionRestore            = "RESTORE"
	ActionLogin              = "LOGIN"
	ActionPasswordReset      = "PASSWORD_RESET"
	ActionUpload             = "UPLOAD"
)

// Actor describes who performed an action.
type Actor struct {
	UserID   int64
	Username string
	IP       string
	TraceID  string
}

// Entry describes an audit event.
type Entry struct {
	Action     string
	Resource   string
	ResourceID string
	Detail     any
}

// Writer persists audit entries.
type Writer struct {
	now clock.Clock
}

// New builds an audit writer.
func New(now clock.Clock) *Writer {
	if now == nil {
		now = clock.System{}
	}
	return &Writer{now: now}
}

// ActorFrom builds an Actor from the request context.
func ActorFrom(ctx context.Context) Actor {
	a := Actor{
		IP:      logging.ClientIPFromContext(ctx),
		TraceID: logging.TraceIDFromContext(ctx),
	}
	if ac := authx.FromContext(ctx); ac != nil {
		a.UserID = ac.UserID
		a.Username = ac.Username
	}
	return a
}

// Write inserts an audit row using db (a *sql.Tx or *sql.DB). A nil db is a
// no-op (used by services without a direct DB handle).
func (w *Writer) Write(ctx context.Context, db database.DBTX, actor Actor, e Entry) error {
	if db == nil {
		return nil
	}
	var detail any
	if e.Detail != nil {
		b, err := json.Marshal(e.Detail)
		if err != nil {
			return err
		}
		detail = string(b)
	}
	if actor.TraceID == "" {
		actor.TraceID = logging.TraceIDFromContext(ctx)
	}
	_, err := db.ExecContext(ctx, `
		INSERT INTO sys_audit_log (user_id, username, action, resource, resource_id, detail_json, ip, trace_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		database.NullInt64(actor.UserID),
		nullStr(actor.Username),
		strings.ToUpper(e.Action),
		e.Resource,
		nullStr(e.ResourceID),
		detail,
		nullStr(actor.IP),
		nullStr(actor.TraceID),
		w.now.Now(),
	)
	return err
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}
