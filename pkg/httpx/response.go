// Package httpx contains the platform's HTTP edge primitives: JSON/Problem
// responses, the middleware chain (correlation IDs, structured access logs,
// tracing, metrics, recovery, rate limiting, auth) and a server with sane
// timeouts and graceful shutdown.
package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
)

// JSON writes v as a JSON response with the given status code.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("failed to encode JSON response", slog.Any("error", err))
	}
}

// Problem is an RFC 7807 "problem+json" payload — a standardized, machine
// -readable error envelope. Recruiters and integrators both appreciate it.
type Problem struct {
	Type     string         `json:"type"`               // URI reference identifying the problem type
	Title    string         `json:"title"`              // short, human-readable summary
	Status   int            `json:"status"`             // HTTP status code
	Detail   string         `json:"detail,omitempty"`   // human-readable explanation
	Instance string         `json:"instance,omitempty"` // request path / correlation id
	Code     apperr.Code    `json:"code"`               // platform error code
	Errors   map[string]any `json:"errors,omitempty"`   // field-level validation details
}

// statusFromCode maps a transport-agnostic error Code to an HTTP status.
func statusFromCode(code apperr.Code) int {
	switch code {
	case apperr.CodeInvalid:
		return http.StatusBadRequest
	case apperr.CodeUnauthorized:
		return http.StatusUnauthorized
	case apperr.CodeForbidden:
		return http.StatusForbidden
	case apperr.CodeNotFound:
		return http.StatusNotFound
	case apperr.CodeConflict:
		return http.StatusConflict
	case apperr.CodePrecondition:
		return http.StatusPreconditionFailed
	case apperr.CodeRateLimited:
		return http.StatusTooManyRequests
	case apperr.CodeUnavailable:
		return http.StatusServiceUnavailable
	case apperr.CodeTimeout:
		return http.StatusGatewayTimeout
	case apperr.CodeUnimplemented:
		return http.StatusNotImplemented
	default:
		return http.StatusInternalServerError
	}
}

// Error renders err as a Problem response. Internal errors are logged with the
// cause but the client only sees a generic message — never leak internals.
func Error(w http.ResponseWriter, r *http.Request, err error) {
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		ae = apperr.Wrap(err, apperr.CodeInternal, "an unexpected error occurred")
	}

	status := statusFromCode(ae.Code)
	logger := slog.Default()
	if status >= 500 {
		// Server faults are logged at error with the full cause.
		logger.ErrorContext(r.Context(), "request failed",
			slog.String("error", ae.Error()),
			slog.String("code", string(ae.Code)),
			slog.String("path", r.URL.Path))
	}

	detail := ae.Message
	if status >= 500 {
		detail = "internal server error" // sanitized for the client
	}

	JSON(w, status, Problem{
		Type:     "about:blank",
		Title:    http.StatusText(status),
		Status:   status,
		Detail:   detail,
		Instance: RequestIDFromContext(r.Context()),
		Code:     ae.Code,
		Errors:   ae.Fields,
	})
}

// DecodeJSON strictly decodes the request body into dst (rejects unknown
// fields) and returns a typed CodeInvalid error on failure.
func DecodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return apperr.Wrap(err, apperr.CodeInvalid, "malformed request body")
	}
	return nil
}
