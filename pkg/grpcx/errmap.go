// Package grpcx provides the gRPC counterpart to httpx: a hardened server, the
// standard interceptor chain (recovery, correlation, logging, metrics) and the
// translation from the platform's transport-agnostic error model to gRPC status
// codes — the mirror of httpx's HTTP status mapping.
package grpcx

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
)

// ToGRPCCode maps a platform error Code to a gRPC status code.
func ToGRPCCode(code apperr.Code) codes.Code {
	switch code {
	case apperr.CodeInvalid:
		return codes.InvalidArgument
	case apperr.CodeUnauthorized:
		return codes.Unauthenticated
	case apperr.CodeForbidden:
		return codes.PermissionDenied
	case apperr.CodeNotFound:
		return codes.NotFound
	case apperr.CodeConflict:
		return codes.AlreadyExists
	case apperr.CodePrecondition:
		return codes.FailedPrecondition
	case apperr.CodeRateLimited:
		return codes.ResourceExhausted
	case apperr.CodeUnavailable:
		return codes.Unavailable
	case apperr.CodeTimeout:
		return codes.DeadlineExceeded
	case apperr.CodeUnimplemented:
		return codes.Unimplemented
	default:
		return codes.Internal
	}
}

// ToStatus converts any error into a gRPC *status.Status. Internal errors are
// sanitized so we never leak implementation details over the wire.
func ToStatus(err error) *status.Status {
	if err == nil {
		return status.New(codes.OK, "")
	}
	var ae *apperr.Error
	if !apperr.As(err, &ae) {
		return status.New(codes.Internal, "internal server error")
	}
	if ae.Code == apperr.CodeInternal {
		return status.New(codes.Internal, "internal server error")
	}
	return status.New(ToGRPCCode(ae.Code), ae.Message)
}
