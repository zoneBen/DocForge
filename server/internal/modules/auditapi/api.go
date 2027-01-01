// Package auditapi exposes the audit log list endpoint.
package auditapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/authx"
	"docforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

// LogDTO is one audit log entry.
type LogDTO struct {
	ID         string `json:"id"`
	UserID     string `json:"user_id"`
	Username   string `json:"username"`
	Action     string `json:"action"`
	Resource   string `json:"resource"`
	ResourceID string `json:"resource_id"`
	Detail     any    `json:"detail"`
	IP         string `json:"ip"`
	TraceID    string `json:"trace_id"`
	CreatedAt  string `json:"created_at"`
}

type listRequest struct {
	Resource string `query:"resource"`
	Action   string `query:"action"`
	Q        string `query:"q"`
	From     string `query:"from"`
	To       string `query:"to"`
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
}

// Register mounts GET /api/v1/audit-logs.
func Register(api huma.API, db *sql.DB) {
	huma.Register(api, huma.Operation{
		OperationID: "audit-logs.list", Method: http.MethodGet, Path: "/api/v1/audit-logs",
		Summary: "审计日志", Tags: []string{"system"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(authx.PermAuditView)},
	}, func(ctx context.Context, in *listRequest) (*httpx.Out[httpx.Page[LogDTO]], error) {
		if db == nil {
			return nil, apperr.Internal("database is not configured")
		}
		p, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		where := []string{"1=1"}
		args := []any{}
		if r := strings.TrimSpace(in.Resource); r != "" {
			where = append(where, "resource = ?")
			args = append(args, r)
		}
		if a := strings.ToUpper(strings.TrimSpace(in.Action)); a != "" {
			where = append(where, "action = ?")
			args = append(args, a)
		}
		if q := strings.TrimSpace(in.Q); q != "" {
			like := "%" + q + "%"
			where = append(where, "(username LIKE ? OR resource_id LIKE ? OR resource LIKE ? OR detail_json LIKE ?)")
			args = append(args, like, like, like, like)
		}
		for _, d := range []struct{ name, val string }{{"from", in.From}, {"to", in.To}} {
			if d.val == "" {
				continue
			}
			t, perr := parseDate(d.val)
			if perr != nil {
				return nil, apperr.Validation(d.name + " 日期格式须为 yyyy-MM-dd")
			}
			if d.name == "from" {
				where = append(where, "created_at >= ?")
				args = append(args, t)
			} else {
				where = append(where, "created_at < ?")
				args = append(args, t.AddDate(0, 0, 1))
			}
		}
		cond := strings.Join(where, " AND ")
		var total int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_audit_log WHERE `+cond, args...).Scan(&total); err != nil {
			return nil, apperr.Internal("查询审计日志失败").WithCause(err)
		}
		listArgs := append(append([]any{}, args...), p.PageSize, p.Offset())
		rows, err := db.QueryContext(ctx, `
			SELECT id, COALESCE(user_id, 0), COALESCE(username, ''), action, resource, COALESCE(resource_id, ''),
			       detail_json, COALESCE(ip, ''), COALESCE(trace_id, ''), created_at
			FROM sys_audit_log WHERE `+cond+` ORDER BY id DESC LIMIT ? OFFSET ?`, listArgs...)
		if err != nil {
			return nil, apperr.Internal("查询审计日志失败").WithCause(err)
		}
		defer rows.Close()
		items := []LogDTO{}
		for rows.Next() {
			var id, userID int64
			var username, action, resource, resourceID, ip, traceID string
			var detail sql.NullString
			var createdAt time.Time
			if err := rows.Scan(&id, &userID, &username, &action, &resource, &resourceID, &detail, &ip, &traceID, &createdAt); err != nil {
				return nil, apperr.Internal("查询审计日志失败").WithCause(err)
			}
			dto := LogDTO{
				ID: itoa(id), Username: username, Action: action, Resource: resource, ResourceID: resourceID,
				IP: ip, TraceID: traceID, CreatedAt: createdAt.UTC().Format(time.RFC3339),
			}
			if userID > 0 {
				dto.UserID = itoa(userID)
			}
			if detail.Valid && detail.String != "" {
				var v any
				if json.Unmarshal([]byte(detail.String), &v) == nil {
					dto.Detail = v
				} else {
					dto.Detail = detail.String
				}
			}
			items = append(items, dto)
		}
		if err := rows.Err(); err != nil {
			return nil, apperr.Internal("查询审计日志失败").WithCause(err)
		}
		return httpx.Wrap(*httpx.NewPage(items, total, p)), nil
	})
}

func parseDate(s string) (time.Time, error) {
	return time.Parse("2006-01-02", strings.TrimSpace(s))
}

func itoa(v int64) string {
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
