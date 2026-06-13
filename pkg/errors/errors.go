// Package errors defines a small, transport-agnostic error model that lets the
// domain and application layers express *what kind* of failure occurred without
// importing net/http or google.golang.org/grpc. Inbound adapters translate the
// Code into the right protocol status (see ToHTTPStatus / ToGRPCCode).
//
// This is the seam that keeps the hexagon clean: business logic returns
// errors.New(errors.CodeNotFound, ...) and never knows about 404 vs gRPC 5.
package errors

import (
	"errors"
	"fmt"
)

// Code is a coarse, transport-independent error classification.
type Code string

// The platform error codes — coarse, transport-independent classifications
// that inbound adapters map to HTTP statuses / gRPC codes.
const (
	CodeInvalid       Code = "invalid_argument"  // 400 / INVALID_ARGUMENT
	CodeUnauthorized  Code = "unauthenticated"   // 401 / UNAUTHENTICATED
	CodeForbidden     Code = "permission_denied" // 403 / PERMISSION_DENIED
	CodeNotFound      Code = "not_found"         // 404 / NOT_FOUND
	CodeConflict      Code = "conflict"          // 409 / ALREADY_EXISTS
	CodeRateLimited   Code = "rate_limited"      // 429 / RESOURCE_EXHAUSTED
	CodeInternal      Code = "internal"          // 500 / INTERNAL
	CodeUnavailable   Code = "unavailable"       // 503 / UNAVAILABLE
	CodeTimeout       Code = "deadline_exceeded" // 504 / DEADLINE_EXCEEDED
	CodePrecondition  Code = "failed_precondition"
	CodeUnimplemented Code = "unimplemented"
)

// Error is the platform's structured error type. It carries a classification
// Code, a human-safe Message (returned to clients), an optional wrapped cause
// (logged, never leaked), and arbitrary structured Fields for observability.
type Error struct {
	Code    Code
	Message string
	cause   error
	Fields  map[string]any
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap exposes the wrapped cause for errors.Is / errors.As.
func (e *Error) Unwrap() error { return e.cause }

// WithField attaches a structured field (chainable).
func (e *Error) WithField(k string, v any) *Error {
	if e.Fields == nil {
		e.Fields = make(map[string]any, 1)
	}
	e.Fields[k] = v
	return e
}

// New constructs an Error with a code and message.
func New(code Code, msg string) *Error {
	return &Error{Code: code, Message: msg}
}

// Newf is New with printf formatting.
func Newf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Wrap wraps an existing error with a code and message, preserving the cause.
func Wrap(err error, code Code, msg string) *Error {
	return &Error{Code: code, Message: msg, cause: err}
}

// --- Convenience constructors (most-used codes) ------------------------------

// NotFound builds a CodeNotFound error.
func NotFound(msg string) *Error { return New(CodeNotFound, msg) }

// Invalid builds a CodeInvalid (validation) error.
func Invalid(msg string) *Error { return New(CodeInvalid, msg) }

// Conflict builds a CodeConflict error.
func Conflict(msg string) *Error { return New(CodeConflict, msg) }

// Unauthorized builds a CodeUnauthorized (authentication) error.
func Unauthorized(msg string) *Error { return New(CodeUnauthorized, msg) }

// Forbidden builds a CodeForbidden (authorization) error.
func Forbidden(msg string) *Error { return New(CodeForbidden, msg) }

// Internal builds a CodeInternal error (sanitized before reaching clients).
func Internal(msg string) *Error { return New(CodeInternal, msg) }

// CodeOf extracts the Code from any error, defaulting to CodeInternal for
// errors that aren't part of this model (so unexpected failures fail closed).
func CodeOf(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return CodeInternal
}

// As is a thin re-export so callers don't also import the stdlib errors pkg.
func As(err error, target any) bool { return errors.As(err, target) }

// Is is a thin re-export of errors.Is.
func Is(err, target error) bool { return errors.Is(err, target) }
