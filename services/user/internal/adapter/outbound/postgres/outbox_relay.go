package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/log"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/telemetry"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"
)

var (
	outboxPublished = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "user_outbox_events_published_total",
		Help: "Total outbox events successfully published to the broker.",
	})
	outboxErrors = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "user_outbox_publish_errors_total",
		Help: "Total outbox publish failures (will be retried).",
	})
	outboxPending = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "user_outbox_pending_events",
		Help: "Approximate number of unpublished outbox events (relay lag).",
	})
)

func init() { telemetry.MustRegister(outboxPublished, outboxErrors, outboxPending) }

// Relay is the outbox dispatcher. On an interval it claims a batch of
// unpublished events using FOR UPDATE SKIP LOCKED (so multiple replicas can run
// safely without double-processing), publishes them to the broker, and marks
// them published. Delivery is at-least-once: a crash after publish but before
// commit causes a redelivery, which consumers must tolerate via idempotency.
type Relay struct {
	pool      *pgxpool.Pool
	publisher domain.EventPublisher
	interval  time.Duration
	batchSize int
}

// NewRelay constructs the relay.
func NewRelay(pool *pgxpool.Pool, publisher domain.EventPublisher, interval time.Duration, batchSize int) *Relay {
	if interval <= 0 {
		interval = time.Second
	}
	if batchSize <= 0 {
		batchSize = 100
	}
	return &Relay{pool: pool, publisher: publisher, interval: interval, batchSize: batchSize}
}

// Run polls until ctx is cancelled. Designed to be supervised by pkg/run.
func (r *Relay) Run(ctx context.Context) error {
	logger := log.FromContext(ctx)
	logger.Info("outbox relay started", "interval", r.interval.String(), "batch", r.batchSize)
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("outbox relay stopping")
			return nil
		case <-ticker.C:
			if n, err := r.dispatchBatch(ctx); err != nil {
				logger.Error("outbox dispatch failed", "error", err)
			} else if n > 0 {
				logger.Debug("outbox batch dispatched", "count", n)
			}
			r.refreshPendingGauge(ctx)
		}
	}
}

func (r *Relay) dispatchBatch(ctx context.Context) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT id, aggregate_type, aggregate_id, event_type, payload, created_at
		  FROM outbox
		 WHERE published_at IS NULL
		 ORDER BY created_at
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, r.batchSize)
	if err != nil {
		return 0, fmt.Errorf("select outbox: %w", err)
	}

	var events []domain.OutboxEvent
	for rows.Next() {
		var (
			e  domain.OutboxEvent
			et string
		)
		if err := rows.Scan(&e.ID, &e.AggregateType, &e.AggregateID, &et, &e.Payload, &e.CreatedAt); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan outbox: %w", err)
		}
		e.Type = domain.EventType(et)
		events = append(events, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(events) == 0 {
		return 0, tx.Commit(ctx)
	}

	published := make([]uuid.UUID, 0, len(events))
	for _, e := range events {
		if err := r.publisher.Publish(ctx, e); err != nil {
			outboxErrors.Inc()
			log.FromContext(ctx).Error("publish failed; will retry", "event_id", e.ID, "error", err)
			break // stop at first failure; preserve ordering, retry next tick
		}
		published = append(published, e.ID)
	}

	if len(published) > 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE outbox SET published_at = now() WHERE id = ANY($1)`, published); err != nil {
			return 0, fmt.Errorf("mark published: %w", err)
		}
		outboxPublished.Add(float64(len(published)))
	}
	return len(published), tx.Commit(ctx)
}

func (r *Relay) refreshPendingGauge(ctx context.Context) {
	var n int64
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM outbox WHERE published_at IS NULL`).Scan(&n); err == nil {
		outboxPending.Set(float64(n))
	}
}
