package grpcx

import (
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
)

// NewServer builds a gRPC server with OTel tracing (stats handler), the platform
// interceptor chain, and keepalive/enforcement policies that protect against
// connection-exhaustion and half-open connections.
func NewServer(extra ...grpc.ServerOption) *grpc.Server {
	opts := make([]grpc.ServerOption, 0, 5+len(extra))
	opts = append(
		opts,
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		UnaryServerChain(),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			MaxConnectionIdle:     15 * time.Minute,
			MaxConnectionAge:      30 * time.Minute, // forces periodic LB rebalancing
			MaxConnectionAgeGrace: 10 * time.Second,
			Time:                  30 * time.Second,
			Timeout:               10 * time.Second,
		}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             10 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.MaxRecvMsgSize(4<<20), // 4 MiB
	)
	opts = append(opts, extra...)
	return grpc.NewServer(opts...)
}

// DialOptions returns the client-side counterpart: OTel tracing + keepalive.
// Services dialing each other (e.g. the gateway → user-service) use these.
func DialOptions(extra ...grpc.DialOption) []grpc.DialOption {
	opts := make([]grpc.DialOption, 0, 2+len(extra))
	opts = append(
		opts,
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                30 * time.Second,
			Timeout:             10 * time.Second,
			PermitWithoutStream: true,
		}),
	)
	return append(opts, extra...)
}
