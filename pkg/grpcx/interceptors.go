package grpcx

import (
	"context"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/log"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/telemetry"
)

const requestIDMetadataKey = "x-request-id"

var (
	grpcRequestsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "grpc_server_handled_total",
		Help: "Total gRPC unary RPCs handled, partitioned by method and code.",
	}, []string{"method", "code"})

	grpcRequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "grpc_server_handling_seconds",
		Help:    "gRPC unary RPC latency distribution.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "code"})
)

func init() {
	telemetry.MustRegister(grpcRequestsTotal, grpcRequestDuration)
}

// UnaryServerChain returns the platform's ordered unary interceptor chain.
func UnaryServerChain() grpc.ServerOption {
	return grpc.ChainUnaryInterceptor(
		unaryRecovery,
		unaryCorrelation,
		unaryLoggingAndMetrics,
		unaryErrorMapping, // outermost-effect: runs last, normalizes the error
	)
}

// unaryRecovery converts panics into INTERNAL errors instead of crashing the
// server goroutine.
func unaryRecovery(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	defer func() {
		if r := recover(); r != nil {
			log.FromContext(ctx).Error("grpc panic recovered",
				"panic", r, "stack", string(debug.Stack()))
			err = status.Error(codes.Internal, "internal server error")
		}
	}()
	return handler(ctx, req)
}

// unaryCorrelation extracts/creates a request ID, mirrors it back as a trailer,
// and binds a request-scoped logger onto the context.
func unaryCorrelation(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	reqID := uuid.NewString()
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get(requestIDMetadataKey); len(vals) > 0 && vals[0] != "" {
			reqID = vals[0]
		}
	}
	_ = grpc.SetHeader(ctx, metadata.Pairs(requestIDMetadataKey, reqID))
	ctx, _ = log.With(ctx, "request_id", reqID, "grpc.method", info.FullMethod)
	return handler(ctx, req)
}

// unaryLoggingAndMetrics records latency/outcome for every RPC.
func unaryLoggingAndMetrics(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	start := time.Now()
	resp, err := handler(ctx, req)

	code := status.Code(err)
	if err != nil {
		var ae *apperr.Error
		if apperr.As(err, &ae) {
			code = ToGRPCCode(ae.Code)
		}
	}
	dur := time.Since(start)
	grpcRequestsTotal.WithLabelValues(info.FullMethod, code.String()).Inc()
	grpcRequestDuration.WithLabelValues(info.FullMethod, code.String()).Observe(dur.Seconds())

	logger := log.FromContext(ctx)
	attrs := []any{"grpc.code", code.String(), "duration_ms", strconv.FormatInt(dur.Milliseconds(), 10)}
	if err != nil && code != codes.OK {
		logger.Error("grpc request failed", append(attrs, "error", err.Error())...)
	} else {
		logger.Info("grpc request", attrs...)
	}
	return resp, err
}

// unaryErrorMapping normalizes any returned error into a proper gRPC status,
// applying the platform code mapping and sanitizing internal errors.
func unaryErrorMapping(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	resp, err := handler(ctx, req)
	if err == nil {
		return resp, nil
	}
	// Platform error → apply the code mapping (and sanitize internals).
	var ae *apperr.Error
	if apperr.As(err, &ae) {
		return resp, ToStatus(err).Err()
	}
	// Already a gRPC status (e.g. propagated from a downstream call)? Keep it.
	if _, ok := status.FromError(err); ok {
		return resp, err
	}
	// Unknown error type → fail closed as INTERNAL.
	return resp, status.Error(codes.Internal, "internal server error")
}
