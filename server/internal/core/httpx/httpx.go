// Package httpx holds HTTP helpers: pagination, JSON responses, the error
// writer, and the huma error hook that renders the flat error envelope.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/logging"
)

// Pagination holds a validated page request.
type Pagination struct {
	Page     int
	PageSize int
}

const (
	DefaultPage     = 1
	DefaultPageSize = 20
	MaxPageSize     = 200
)

// DefaultPagination returns page 1 / size 20.
func DefaultPagination() Pagination {
	return Pagination{Page: DefaultPage, PageSize: DefaultPageSize}
}

// ParsePagination parses query strings tolerantly; empty values fall back to defaults.
func ParsePagination(pageStr, sizeStr string) (Pagination, error) {
	p := DefaultPagination()
	if pageStr != "" {
		v, err := strconv.Atoi(pageStr)
		if err != nil || v < 1 {
			return p, apperr.Validation("page 必须为不小于 1 的整数")
		}
		p.Page = v
	}
	if sizeStr != "" {
		v, err := strconv.Atoi(sizeStr)
		if err != nil || v < 1 || v > MaxPageSize {
			return p, apperr.Validation("page_size 必须为 1 到 200 的整数")
		}
		p.PageSize = v
	}
	return p, nil
}

// Offset returns the SQL offset.
func (p Pagination) Offset() int {
	return (p.Page - 1) * p.PageSize
}

// Page is the standard list response envelope.
type Page[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// NewPage normalizes nil slices to [] and fills the paging metadata.
func NewPage[T any](items []T, total int64, p Pagination) *Page[T] {
	if items == nil {
		items = []T{}
	}
	return &Page[T]{Items: items, Total: total, Page: p.Page, PageSize: p.PageSize}
}

// OKResponse is returned for mutations with no payload.
type OKResponse struct {
	OK bool `json:"ok"`
}

// NewOK returns {"ok":true}.
func NewOK() *OKResponse { return &OKResponse{OK: true} }

// Out is the huma response wrapper: its Body field is serialized as the JSON
// response body (huma ignores fields without a Body/header role).
type Out[T any] struct {
	Body T
}

// Wrap wraps a response payload for a huma handler.
func Wrap[T any](v T) *Out[T] { return &Out[T]{Body: v} }

// JSON writes a JSON response.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes the flat error envelope for a chi-level handler.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	e := apperr.From(err)
	if e.TraceID == "" {
		if ctx := r.Context(); ctx != nil {
			e = e.WithTrace(logging.TraceIDFromContext(ctx))
		}
	}
	JSON(w, e.GetStatus(), e)
}

// TraceFrom returns the trace id stored in ctx.
func TraceFrom(ctx context.Context) string {
	return logging.TraceIDFromContext(ctx)
}

// ParseID parses a positive int64 identifier from a path/query string.
func ParseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation("无效的 ID: " + raw)
	}
	return id, nil
}

// CodeForStatus maps a bare HTTP status to an application error code.
func CodeForStatus(status int) apperr.Code {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return apperr.CodeValidation
	case http.StatusUnauthorized:
		return apperr.CodeUnauthorized
	case http.StatusForbidden:
		return apperr.CodeForbidden
	case http.StatusNotFound:
		return apperr.CodeNotFound
	case http.StatusConflict:
		return apperr.CodeConflict
	case http.StatusTooManyRequests:
		return apperr.CodeRateLimited
	case http.StatusServiceUnavailable:
		return apperr.CodeRendererUnavailable
	default:
		return apperr.CodeInternal
	}
}

// InstallHumaErrorHook makes huma render the flat error envelope for input
// validation and default errors. Handler-returned *apperr.Error values already
// implement huma.StatusError and are marshaled directly.
func InstallHumaErrorHook() {
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		return humaProblem("", status, msg, errs...)
	}
	huma.NewErrorWithContext = func(ctx huma.Context, status int, msg string, errs ...error) huma.StatusError {
		traceID := ""
		if ctx != nil {
			traceID = logging.TraceIDFromContext(ctx.Context())
		}
		return humaProblem(traceID, status, msg, errs...)
	}
}

func humaProblem(traceID string, status int, msg string, errs ...error) huma.StatusError {
	code := CodeForStatus(status)
	message := msg
	if message == "" {
		message = http.StatusText(status)
	}
	fields := make([]apperr.FieldError, 0, len(errs))
	for _, err := range errs {
		if err == nil {
			continue
		}
		if e, ok := apperr.As(err); ok {
			code = e.Code
			if msg == "" {
				message = e.Message
			}
			fields = append(fields, e.FieldErrors...)
			continue
		}
		var detailer huma.ErrorDetailer
		if errors.As(err, &detailer) {
			if d := detailer.ErrorDetail(); d != nil {
				fields = append(fields, apperr.FieldError{Field: d.Location, Message: d.Message})
			}
			continue
		}
		fields = append(fields, apperr.FieldError{Message: err.Error()})
	}
	e := &apperr.Error{Code: code, Message: message, FieldErrors: fields, TraceID: traceID}
	if status > 0 {
		e = e.WithStatus(status)
	}
	return e
}
