// Command server is the Audit Service (placeholder, but functional).
//
// It consumes EVERY user domain event and records an immutable, append-only
// audit entry (here, a structured log line; in production this would be an
// append-only store / WORM bucket / compliance log). Because it shares the same
// event stream as Notification but a DIFFERENT consumer group, both services
// independently receive every event — the fan-out property of log-based
// messaging (Kafka), not a queue.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/config"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/health"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/httpx"
	platkafka "github.com/jahidul-mallick/go-microservices-production-template/pkg/kafka"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/log"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/run"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/telemetry"
)

type cloudEvent struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Source  string          `json:"source"`
	Subject string          `json:"subject"`
	Time    time.Time       `json:"time"`
	Data    json.RawMessage `json:"data"`
}

func main() {
	if err := realMain(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

func realMain() error {
	_ = config.LoadDotEnv(".env")
	serviceName := config.String("SERVICE_NAME", "audit-service")
	env := config.String("ENVIRONMENT", "development")
	brokers := config.Strings("KAFKA_BROKERS", []string{"localhost:9092"})
	topic := config.String("KAFKA_TOPIC_USER_EVENTS", "user.events.v1")
	group := config.String("KAFKA_CONSUMER_GROUP", "audit-service")
	adminPort := config.Int("ADMIN_PORT", 9091)

	logger := log.New(log.Config{
		Level: config.String("LOG_LEVEL", "info"), Format: config.String("LOG_FORMAT", "json"),
		Service: serviceName, Version: config.String("VERSION", "dev"), Env: env,
	})
	ctx := log.WithContext(context.Background(), logger)

	shutdownTracing, err := telemetry.Init(ctx, telemetry.Config{
		ServiceName: serviceName, Namespace: config.String("OTEL_SERVICE_NAMESPACE", "platform"),
		Environment: env, Endpoint: config.String("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4317"),
		Insecure:     config.Bool("OTEL_EXPORTER_OTLP_INSECURE", true),
		SamplerRatio: config.Float("OTEL_TRACES_SAMPLER_RATIO", 1.0), Enabled: config.Bool("OTEL_ENABLED", true),
	})
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTracing(context.Background()) }()

	consumer, err := platkafka.NewConsumer(brokers, group, topic)
	if err != nil {
		return fmt.Errorf("kafka consumer: %w", err)
	}
	defer consumer.Close()

	auditLog := logger.With("log_type", "audit") // dedicated audit channel
	//nolint:unparam // error return is required by the platkafka.Handler signature.
	handler := func(ctx context.Context, msg platkafka.Message) error {
		var evt cloudEvent
		if err := json.Unmarshal(msg.Value, &evt); err != nil {
			log.FromContext(ctx).Error("poison audit message → dead-letter", "error", err)
			return nil
		}
		// Immutable audit record. Append-only by construction.
		auditLog.LogAttrs(
			ctx, slog.LevelInfo, "audit.event",
			slog.String("event_id", evt.ID),
			slog.String("action", evt.Type),
			slog.String("resource", "user/"+evt.Subject),
			slog.String("source", evt.Source),
			slog.String("occurred_at", evt.Time.Format(time.RFC3339Nano)),
		)
		return nil
	}

	checker := health.New(2 * time.Second)
	checker.AddReadiness("kafka", brokerReachable(brokers))
	adminServer := &http.Server{Addr: fmt.Sprintf(":%d", adminPort), Handler: httpx.AdminMux(checker), ReadHeaderTimeout: 5 * time.Second}

	logger.Info("audit-service consuming", "topic", topic, "group", group)
	return run.Run(
		ctx, config.Duration("SHUTDOWN_TIMEOUT", 20*time.Second),
		run.Component{Name: "consumer", Start: func(ctx context.Context) error { return consumer.Run(ctx, handler) }},
		run.Component{
			Name:  "admin",
			Start: func(context.Context) error { return ignoreClosed(adminServer.ListenAndServe()) },
			Stop:  func(ctx context.Context) error { return adminServer.Shutdown(ctx) },
		},
	)
}

func ignoreClosed(err error) error {
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func brokerReachable(brokers []string) func(context.Context) error {
	return func(ctx context.Context) error {
		if len(brokers) == 0 {
			return fmt.Errorf("no brokers configured")
		}
		d := net.Dialer{Timeout: time.Second}
		conn, err := d.DialContext(ctx, "tcp", brokers[0])
		if err != nil {
			return err
		}
		_ = conn.Close()
		return nil
	}
}
