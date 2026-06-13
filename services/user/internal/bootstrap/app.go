// Package bootstrap performs composition-root wiring: it constructs the
// infrastructure adapters, injects them into the application layer, and returns
// the set of supervised components (servers + relay) plus a cleanup function.
// This is the ONLY place that knows about every concrete dependency.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	userv1 "github.com/jahidul-mallick/go-microservices-production-template/api/gen/go/platform/user/v1"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/auth"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/grpcx"
	plathealth "github.com/jahidul-mallick/go-microservices-production-template/pkg/health"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/httpx"
	platkafka "github.com/jahidul-mallick/go-microservices-production-template/pkg/kafka"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/log"
	platpg "github.com/jahidul-mallick/go-microservices-production-template/pkg/postgres"
	platredis "github.com/jahidul-mallick/go-microservices-production-template/pkg/redis"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/run"

	grpcadapter "github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/adapter/inbound/grpc"
	httpadapter "github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/adapter/inbound/http"
	kafkaadapter "github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/adapter/outbound/kafka"
	pgadapter "github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/adapter/outbound/postgres"
	rediscache "github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/adapter/outbound/rediscache"
	secadapter "github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/adapter/outbound/security"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/app"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/config"
)

// App is the assembled, runnable application.
type App struct {
	Components []run.Component
	cleanup    func()
}

// Cleanup releases infrastructure resources (pools, clients). Call after Run.
func (a *App) Cleanup() {
	if a.cleanup != nil {
		a.cleanup()
	}
}

// Infra bundles the constructed infrastructure clients (also used by `migrate`).
type Infra struct {
	Pool     *pgxpool.Pool
	Redis    *redis.Client
	Producer *platkafka.Producer
}

// NewInfra constructs the infrastructure clients (DB/cache/broker).
func NewInfra(ctx context.Context, cfg config.Config) (*Infra, error) {
	pool, err := platpg.NewPool(ctx, platpg.Config{
		DSN:             cfg.PostgresDSN,
		MaxConns:        cfg.PGMaxConns,
		MinConns:        cfg.PGMinConns,
		MaxConnLifetime: cfg.PGMaxConnLifetime,
	})
	if err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}

	rdb, err := platredis.New(ctx, platredis.Config{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("redis: %w", err)
	}

	producer, err := platkafka.NewProducer(cfg.KafkaBrokers)
	if err != nil {
		pool.Close()
		_ = rdb.Close()
		return nil, fmt.Errorf("kafka: %w", err)
	}

	return &Infra{Pool: pool, Redis: rdb, Producer: producer}, nil
}

// Close releases all infra clients.
func (i *Infra) Close() {
	if i.Producer != nil {
		i.Producer.Close()
	}
	if i.Redis != nil {
		_ = i.Redis.Close()
	}
	if i.Pool != nil {
		i.Pool.Close()
	}
}

// Build wires the full application graph and returns the runnable App.
func Build(ctx context.Context, cfg config.Config) (*App, error) {
	logger := log.FromContext(ctx)

	infra, err := NewInfra(ctx, cfg)
	if err != nil {
		return nil, err
	}

	// Best-effort topic creation outside production (auto-create may be off).
	if cfg.Environment != "production" {
		if err := platkafka.EnsureTopics(ctx, cfg.KafkaBrokers, 3, 1, cfg.KafkaTopicUserEvents); err != nil {
			logger.Warn("could not ensure kafka topic (continuing)", "error", err)
		}
	}

	// --- Outbound adapters → application layer (dependency inversion) --------
	repo := pgadapter.NewRepository(infra.Pool)
	cache := rediscache.NewCache(infra.Redis, cfg.CacheTTL)
	hasher := secadapter.NewBcryptHasher(cfg.BcryptCost)
	publisher := kafkaadapter.NewPublisher(infra.Producer, cfg.KafkaTopicUserEvents, "/"+cfg.ServiceName)
	service := app.NewService(repo, cache, hasher)
	relay := pgadapter.NewRelay(infra.Pool, publisher, cfg.OutboxInterval, cfg.OutboxBatchSize)

	// --- Health checks (readiness gates on every hard dependency) -----------
	checker := plathealth.New(2 * time.Second)
	checker.AddReadiness("postgres", platpg.HealthCheck(infra.Pool))
	checker.AddReadiness("redis", platredis.HealthCheck(infra.Redis))
	checker.AddReadiness("kafka", infra.Producer.Ping)
	checker.AddStartup("postgres", platpg.HealthCheck(infra.Pool))

	verifier := auth.NewVerifier(auth.VerifierConfig{
		SigningKey: cfg.JWTSigningKey,
		Issuer:     cfg.JWTIssuer,
		Audience:   cfg.JWTAudience,
		Leeway:     30 * time.Second,
	})

	// --- Inbound adapters ----------------------------------------------------
	handler := httpadapter.NewHandler(service)
	apiRouter := httpadapter.NewRouter(handler, httpadapter.RouterConfig{
		Verifier:    verifier,
		AuthEnabled: cfg.AuthEnabled,
		RateLimit:   httpx.RateLimitConfig{RPS: cfg.RateLimitRPS, Burst: cfg.RateLimitBurst},
	})
	apiServer := httpx.NewServer(httpx.ServerConfig{
		Addr:         addr(cfg.HTTPPort),
		ReadTimeout:  cfg.HTTPReadTimeout,
		WriteTimeout: cfg.HTTPWriteTimeout,
		IdleTimeout:  cfg.HTTPIdleTimeout,
	}, apiRouter)

	adminServer := &http.Server{
		Addr:              addr(cfg.AdminPort),
		Handler:           httpx.AdminMux(checker),
		ReadHeaderTimeout: 5 * time.Second,
	}

	grpcServer := grpcx.NewServer()
	userv1.RegisterUserServiceServer(grpcServer, grpcadapter.NewServer(service))
	healthSrv := health.NewServer()
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(grpcServer, healthSrv)
	reflection.Register(grpcServer)

	var lc net.ListenConfig
	grpcListener, err := lc.Listen(ctx, "tcp", addr(cfg.GRPCPort))
	if err != nil {
		infra.Close()
		return nil, fmt.Errorf("grpc listen: %w", err)
	}

	components := []run.Component{
		httpComponent("http-api", apiServer, checker),
		httpComponent("admin", adminServer, nil),
		grpcComponent("grpc", grpcServer, grpcListener),
		{Name: "outbox-relay", Start: relay.Run},
	}

	logger.Info("application wired",
		"http_port", cfg.HTTPPort, "grpc_port", cfg.GRPCPort, "admin_port", cfg.AdminPort,
		"auth_enabled", cfg.AuthEnabled)

	return &App{Components: components, cleanup: infra.Close}, nil
}

func httpComponent(name string, srv *http.Server, checker *plathealth.Checker) run.Component {
	return run.Component{
		Name: name,
		Start: func(context.Context) error {
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		},
		Stop: func(ctx context.Context) error {
			if checker != nil {
				checker.SetShuttingDown() // fail readiness so we drain from LB rotation
			}
			return srv.Shutdown(ctx)
		},
	}
}

func grpcComponent(name string, srv *grpc.Server, lis net.Listener) run.Component {
	return run.Component{
		Name: name,
		Start: func(context.Context) error {
			if err := srv.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
				return err
			}
			return nil
		},
		Stop: func(ctx context.Context) error {
			done := make(chan struct{})
			go func() { srv.GracefulStop(); close(done) }()
			select {
			case <-done:
			case <-ctx.Done():
				srv.Stop() // deadline exceeded: force close
			}
			return nil
		},
	}
}

func addr(port int) string { return fmt.Sprintf(":%d", port) }
