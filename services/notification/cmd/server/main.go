// Command server is the Notification Service (placeholder, but functional).
//
// It is an event-driven CONSUMER: it subscribes to user.events.v1 and "sends"
// notifications (here, logs them). It demonstrates the consumer half of the
// platform's event-driven architecture:
//
//   - at-least-once delivery + idempotent handling (dedupe by CloudEvents id),
//   - trace continuation across Kafka (the producer injected W3C context into
//     headers; we extract it so the whole flow is one trace),
//   - a dead-letter path for poison messages.
//
// Productionising = replace the log with an email/SMS/push provider and back the
// idempotency set with Redis/Postgres. See docs/system-design/event-flow.md.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/config"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/health"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/httpx"
	platkafka "github.com/jahidul-mallick/go-microservices-production-template/pkg/kafka"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/log"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/run"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/telemetry"
)

var tracer = otel.Tracer("notification-service")

type cloudEvent struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Subject string          `json:"subject"`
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
	serviceName := config.String("SERVICE_NAME", "notification-service")
	env := config.String("ENVIRONMENT", "development")
	brokers := config.Strings("KAFKA_BROKERS", []string{"localhost:9092"})
	topic := config.String("KAFKA_TOPIC_USER_EVENTS", "user.events.v1")
	group := config.String("KAFKA_CONSUMER_GROUP", "notification-service")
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

	dedupe := newDedupe()
	handler := func(ctx context.Context, msg platkafka.Message) error {
		// Continue the producer's trace across the broker boundary.
		ctx = otel.GetTextMapPropagator().Extract(ctx, mapCarrier(msg.Headers))
		ctx, span := tracer.Start(ctx, "notification.consume")
		defer span.End()

		var evt cloudEvent
		if err := json.Unmarshal(msg.Value, &evt); err != nil {
			// Malformed event: do NOT block the partition forever — this is the
			// dead-letter case. Log and ACK (return nil); a real impl would
			// produce to <topic>.dlq for later inspection.
			log.FromContext(ctx).Error("poison message → dead-letter", "error", err)
			return nil
		}
		span.SetAttributes(attribute.String("event.id", evt.ID), attribute.String("event.type", evt.Type))

		if dedupe.seen(evt.ID) {
			log.FromContext(ctx).Debug("duplicate event ignored (idempotent)", "event_id", evt.ID)
			return nil
		}

		switch evt.Type {
		case "platform.user.created.v1":
			log.FromContext(ctx).Info("sending welcome notification", "event_id", evt.ID, "user_id", evt.Subject)
		case "platform.user.updated.v1":
			log.FromContext(ctx).Info("sending profile-updated notification", "event_id", evt.ID, "user_id", evt.Subject)
		default:
			log.FromContext(ctx).Debug("ignoring event type", "type", evt.Type)
		}
		dedupe.mark(evt.ID)
		return nil
	}

	checker := health.New(2 * time.Second)
	checker.AddReadiness("kafka", brokerReachable(brokers))
	adminServer := &http.Server{Addr: fmt.Sprintf(":%d", adminPort), Handler: httpx.AdminMux(checker), ReadHeaderTimeout: 5 * time.Second}

	logger.Info("notification-service consuming", "topic", topic, "group", group)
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

// dedupe is an in-memory idempotency set. NOTE: per-instance only — in
// production back this with Redis/Postgres so dedupe survives restarts and
// works across replicas.
type dedupe struct {
	mu  sync.Mutex
	ids map[string]struct{}
}

func newDedupe() *dedupe { return &dedupe{ids: make(map[string]struct{})} }
func (d *dedupe) seen(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.ids[id]
	return ok
}

func (d *dedupe) mark(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ids[id] = struct{}{}
}

// mapCarrier adapts Kafka headers to the OTel TextMapCarrier for trace extraction.
type mapCarrier map[string]string

func (c mapCarrier) Get(k string) string { return c[k] }
func (c mapCarrier) Set(k, v string)     { c[k] = v }
func (c mapCarrier) Keys() []string {
	ks := make([]string, 0, len(c))
	for k := range c {
		ks = append(ks, k)
	}
	return ks
}
