// Package apperr defines the application error type and error codes.
// The wire envelope is flat: { "code", "message", "field_errors"?, "trace_id" }.
package apperr

import (
	"errors"
	"net/http"
)

// Code is a stable machine-readable error code.
type Code string

const (
	CodeValidation          Code = "VALIDATION_FAILED"
	CodeUnauthorized        Code = "UNAUTHORIZED"
	CodeForbidden           Code = "FORBIDDEN"
	CodeNotFound            Code = "NOT_FOUND"
	CodeConflict            Code = "CONFLICT"
	CodeVersionConflict     Code = "VERSION_CONFLICT"
	CodeInvalidState        Code = "INVALID_STATE"
	CodeRateLimited         Code = "RATE_LIMITED"
	CodeInternal            Code = "INTERNAL"
	CodeRendererUnavailable Code = "PRINT_RENDERER_UNAVAILABLE"
	CodeRenderFailed        Code = "PRINT_RENDER_FAILED"
)

// FieldError locates a validation problem on a request field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Error is the application error returned by services and handlers.
// It implements huma.StatusError via GetStatus.
type Error struct {
	Code        Code         `json:"code"`
	Message     string       `json:"message"`
	FieldErrors []FieldError `json:"field_errors,omitempty"`
	TraceID     string       `json:"trace_id,omitempty"`
	status      int
	cause       error
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	return string(e.Code) + ": " + e.Message
}

// Unwrap exposes the wrapped cause.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// GetStatus implements huma.StatusError.
func (e *Error) GetStatus() int {
	if e == nil {
		return http.StatusInternalServerError
	}
	if e.status != 0 {
		return e.status
	}
	return StatusFor(e.Code)
}

func (e *Error) clone() *Error {
	c := *e
	if e.FieldErrors != nil {
		c.FieldErrors = append([]FieldError(nil), e.FieldErrors...)
	}
	return &c
}

// WithField returns a copy carrying an additional field error.
func (e *Error) WithField(field, message string) *Error {
	c := e.clone()
	c.FieldErrors = append(c.FieldErrors, FieldError{Field: field, Message: message})
	return c
}

// WithFields returns a copy carrying additional field errors.
func (e *Error) WithFields(fields []FieldError) *Error {
	c := e.clone()
	c.FieldErrors = append(c.FieldErrors, fields...)
	return c
}

// WithTrace returns a copy carrying the trace id.
func (e *Error) WithTrace(traceID string) *Error {
	if e == nil {
		return nil
	}
	c := e.clone()
	c.TraceID = traceID
	return c
}

// WithCause returns a copy wrapping the cause (never serialized).
func (e *Error) WithCause(err error) *Error {
	if e == nil {
		return nil
	}
	c := e.clone()
	c.cause = err
	return c
}

// WithStatus returns a copy with an explicit HTTP status override.
func (e *Error) WithStatus(status int) *Error {
	c := e.clone()
	c.status = status
	return c
}

// StatusFor maps an error code to its default HTTP status.
func StatusFor(code Code) int {
	switch code {
	case CodeValidation:
		return http.StatusBadRequest
	case CodeUnauthorized:
		return http.StatusUnauthorized
	case CodeForbidden:
		return http.StatusForbidden
	case CodeNotFound:
		return http.StatusNotFound
	case CodeConflict, CodeVersionConflict:
		return http.StatusConflict
	case CodeInvalidState:
		return http.StatusUnprocessableEntity
	case CodeRateLimited:
		return http.StatusTooManyRequests
	case CodeRendererUnavailable:
		return http.StatusServiceUnavailable
	case CodeRenderFailed:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

// New builds an error with an explicit code.
func New(code Code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Validation builds a 400 validation error.
func Validation(message string) *Error { return New(CodeValidation, message) }

// ValidationField builds a 400 validation error for one field.
func ValidationField(field, message string) *Error {
	return Validation(message).WithField(field, message)
}

// Unauthorized builds a 401 error.
func Unauthorized(message string) *Error { return New(CodeUnauthorized, message) }

// Forbidden builds a 403 error.
func Forbidden(message string) *Error { return New(CodeForbidden, message) }

// NotFound builds a 404 error.
func NotFound(message string) *Error { return New(CodeNotFound, message) }

// Conflict builds a 409 error.
func Conflict(message string) *Error { return New(CodeConflict, message) }

// VersionConflict builds a 409 optimistic-lock conflict error.
func VersionConflict(message string) *Error { return New(CodeVersionConflict, message) }

// InvalidState builds a 422 invalid-state error.
func InvalidState(message string) *Error { return New(CodeInvalidState, message) }

// RateLimited builds a 429 error.
func RateLimited(message string) *Error { return New(CodeRateLimited, message) }

// Internal builds a 500 error.
func Internal(message string) *Error { return New(CodeInternal, message) }

// RendererUnavailable builds a 503 error.
func RendererUnavailable(message string) *Error {
	return New(CodeRendererUnavailable, message)
}

// RenderFailed builds a print render failure error.
func RenderFailed(message string) *Error { return New(CodeRenderFailed, message) }

// As extracts an *Error from an error chain.
func As(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) && e != nil {
		return e, true
	}
	return nil, false
}

// From converts any error into an *Error (unknown errors become INTERNAL).
func From(err error) *Error {
	if err == nil {
		return nil
	}
	if e, ok := As(err); ok {
		return e
	}
	return Internal("服务器内部错误").WithCause(err)
}
