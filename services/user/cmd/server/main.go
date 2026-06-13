// Command server is the user-service entrypoint.
//
// Usage:
//
//	server              run the service (HTTP + gRPC + admin + outbox relay)
//	server migrate up   apply database migrations
//	server migrate down roll back the most recent migration
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/config"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/log"
	platpg "github.com/jahidul-mallick/go-microservices-production-template/pkg/postgres"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/run"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/telemetry"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/version"

	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/bootstrap"
	usercfg "github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/config"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/migrations"
)

func main() {
	if err := realMain(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

func realMain() error {
	// Local-dev convenience: load .env if present (no-op in real environments).
	_ = config.LoadDotEnv(".env")
	cfg := usercfg.Load()

	logger := log.New(log.Config{
		Level:   cfg.LogLevel,
		Format:  cfg.LogFormat,
		Service: cfg.ServiceName,
		Version: cfg.Version,
		Env:     cfg.Environment,
	})
	ctx := log.WithContext(context.Background(), logger)
	logger.Info("booting", "build", version.Get().String())

	// Tracing: install the global tracer provider + propagators.
	shutdownTracing, err := telemetry.Init(ctx, telemetry.Config{
		ServiceName:    cfg.ServiceName,
		ServiceVersion: cfg.Version,
		Namespace:      cfg.OTELNamespace,
		Environment:    cfg.Environment,
		Endpoint:       cfg.OTLPEndpoint,
		Insecure:       cfg.OTLPInsecure,
		SamplerRatio:   cfg.OTELSamplerRatio,
		Enabled:        cfg.OTELEnabled,
	})
	if err != nil {
		return fmt.Errorf("init telemetry: %w", err)
	}
	defer func() { _ = shutdownTracing(context.Background()) }()

	// `migrate` subcommand.
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		return runMigrate(ctx, cfg, os.Args[2:])
	}

	// Auto-migrate outside production for a frictionless `make up` experience.
	if config.Bool("AUTO_MIGRATE", cfg.Environment != "production") {
		if err := runMigrate(ctx, cfg, []string{"up"}); err != nil {
			return fmt.Errorf("auto-migrate: %w", err)
		}
	}

	app, err := bootstrap.Build(ctx, cfg)
	if err != nil {
		return fmt.Errorf("build app: %w", err)
	}
	defer app.Cleanup()

	return run.Run(ctx, cfg.ShutdownTimeout, app.Components...)
}

func runMigrate(ctx context.Context, cfg usercfg.Config, args []string) error {
	direction := "up"
	if len(args) > 0 {
		direction = args[0]
	}
	pool, err := platpg.NewPool(ctx, platpg.Config{DSN: cfg.PostgresDSN, MaxConns: 4})
	if err != nil {
		return fmt.Errorf("connect for migrate: %w", err)
	}
	defer pool.Close()

	logger := log.FromContext(ctx)
	switch direction {
	case "up":
		if err := platpg.Migrate(ctx, pool, migrations.FS, migrations.Dir); err != nil {
			return err
		}
		logger.Info("migrations applied")
	case "down":
		if err := platpg.Rollback(ctx, pool, migrations.FS, migrations.Dir); err != nil {
			return err
		}
		logger.Info("migration rolled back")
	default:
		return fmt.Errorf("unknown migrate direction %q (use up|down)", direction)
	}
	return nil
}
