// Package kafka wraps franz-go (kgo) with platform defaults: an idempotent,
// acks=all producer for durable event publishing (used by the transactional
// outbox relay), and a group consumer with manual commits for at-least-once
// processing. franz-go is pure Go (no CGO/librdkafka) and high-performance.
package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// Producer is a durable, idempotent Kafka producer.
type Producer struct {
	client *kgo.Client
}

// Header is a Kafka record header (used to propagate trace context, etc).
type Header struct {
	Key   string
	Value string
}

// NewProducer builds a producer configured for durability: idempotent writes
// (no duplicates on retry) and acks from all in-sync replicas (no data loss on
// a single-broker failure). These are the settings the outbox pattern relies on.
func NewProducer(brokers []string) (*Producer, error) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.ProducerBatchCompression(kgo.SnappyCompression(), kgo.NoCompression()),
		kgo.ProducerLinger(5*time.Millisecond),
		kgo.RecordRetries(10),
		kgo.RetryTimeout(30*time.Second),
		// Idempotent producer is on by default in franz-go with acks=all.
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka producer: %w", err)
	}
	return &Producer{client: cl}, nil
}

// Produce synchronously publishes a single record and waits for the broker ack.
// Synchronous publishing is what lets the outbox relay safely mark a row as
// dispatched only after the broker has durably accepted it.
func (p *Producer) Produce(ctx context.Context, topic string, key, value []byte, headers ...Header) error {
	rec := &kgo.Record{Topic: topic, Key: key, Value: value}
	for _, h := range headers {
		rec.Headers = append(rec.Headers, kgo.RecordHeader{Key: h.Key, Value: []byte(h.Value)})
	}
	if err := p.client.ProduceSync(ctx, rec).FirstErr(); err != nil {
		return fmt.Errorf("produce to %s: %w", topic, err)
	}
	return nil
}

// Ping verifies broker connectivity (readiness probe).
func (p *Producer) Ping(ctx context.Context) error { return p.client.Ping(ctx) }

// Close flushes buffered records and closes the client.
func (p *Producer) Close() { p.client.Close() }
