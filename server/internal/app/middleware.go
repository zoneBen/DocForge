package app

import (
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"docforge/server/internal/core/apperr"
	"docforge/server/internal/core/httpx"
	"docforge/server/internal/core/logging"
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9._:\-]{1,64}$`)

// Recover catches panics and renders the error envelope.
func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					logger.Error("panic recovered", "trace_id", logging.TraceIDFromContext(r.Context()),
						"method", r.Method, "path", r.URL.Path, "panic", rec)
					httpx.WriteError(w, r, apperr.Internal("服务器内部错误"))
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// Trace attaches trace/request ids and the client IP to the request context.
func Trace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traceID := strings.TrimSpace(r.Header.Get("X-Trace-Id"))
		if !idPattern.MatchString(traceID) {
			traceID = logging.NewTraceID()
		}
		reqID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if !idPattern.MatchString(reqID) {
			reqID = traceID
		}
		ctx := logging.WithTraceID(r.Context(), traceID)
		ctx = logging.WithRequestID(ctx, reqID)
		ctx = logging.WithClientIP(ctx, logging.ClientIP(r))
		w.Header().Set("X-Trace-Id", traceID)
		w.Header().Set("X-Request-ID", reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// CORS applies an exact allow-list of origins.
func CORS(origins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(origins))
	for _, o := range origins {
		allowed[strings.TrimSpace(o)] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && allowed[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Trace-Id, X-Request-ID")
				w.Header().Set("Access-Control-Expose-Headers", "X-Trace-Id, X-Request-ID")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func (s *statusRecorder) Hijack() (net.Conn, interface{ Close() error }, error) {
	// Not used by DocForge (no websockets); provided for completeness.
	return nil, nil, http.ErrNotSupported
}

// AccessLog logs one structured line per request.
func AccessLog(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)
			if rec.status == 0 {
				rec.status = http.StatusOK
			}
			logger.Info("http request",
				"trace_id", logging.TraceIDFromContext(r.Context()),
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"bytes", rec.bytes,
				"latency_ms", time.Since(start).Milliseconds(),
				"remote_addr", logging.ClientIP(r),
			)
		})
	}
}

// BodyLimit wraps the request body with http.MaxBytesReader.
func BodyLimit(defaultBytes int64, overrides map[string]int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limit := defaultBytes
			if v, ok := overrides[r.URL.Path]; ok && r.Method == http.MethodPost {
				limit = v
			}
			if limit > 0 && r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}
