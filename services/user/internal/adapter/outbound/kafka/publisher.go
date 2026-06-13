// Package kafka is the event-publishing adapter (implements
// domain.EventPublisher). It wraps each outbox event in a CloudEvents-style
// JSON envelope, keys records by aggregate ID for per-user ordering, and
// propagates the active trace context via record headers so the whole flow —
// HTTP → DB → Kafka → consumer — shows up as one distributed trace.
package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	platkafka "github.com/jahidul-mallick/go-microservices-production-template/pkg/kafka"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"
)

// Publisher publishes domain events to a Kafka topic.
type Publisher struct {
	producer *platkafka.Producer
	topic    string
	source   string
}

// NewPublisher constructs the event publisher.
func NewPublisher(producer *platkafka.Producer, topic, source string) *Publisher {
	return &Publisher{producer: producer, topic: topic, source: source}
}

var _ domain.EventPublisher = (*Publisher)(nil)

// envelope is a minimal CloudEvents (v1.0) representation.
type envelope struct {
	SpecVersion string          `json:"specversion"`
	ID          string          `json:"id"`
	Source      string          `json:"source"`
	Type        string          `json:"type"`
	Subject     string          `json:"subject"`
	Time        time.Time       `json:"time"`
	DataSchema  string          `json:"dataschema,omitempty"`
	Data        json.RawMessage `json:"data"`
}

// Publish wraps and sends the event. Returning an error tells the outbox relay
// to retry, so this must only return nil after a durable broker ack.
func (p *Publisher) Publish(ctx context.Context, evt domain.OutboxEvent) error {
	env := envelope{
		SpecVersion: "1.0",
		ID:          evt.ID.String(),
		Source:      p.source,
		Type:        string(evt.Type),
		Subject:     evt.AggregateID,
		Time:        evt.CreatedAt,
		Data:        json.RawMessage(evt.Payload),
	}
	value, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("marshal envelope: %w", err)
	}

	headers := []platkafka.Header{
		{Key: "content-type", Value: "application/cloudevents+json"},
		{Key: "ce-type", Value: string(evt.Type)},
		{Key: "ce-id", Value: evt.ID.String()},
	}
	// Inject W3C trace context so consumers continue the same trace.
	carrier := mapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	for k, v := range carrier {
		headers = append(headers, platkafka.Header{Key: k, Value: v})
	}

	// Key by aggregate id ⇒ all events for a user land on the same partition,
	// preserving per-user ordering.
	return p.producer.Produce(ctx, p.topic, []byte(evt.AggregateID), value, headers...)
}

// mapCarrier adapts a map to the OTel TextMapCarrier interface.
type mapCarrier map[string]string

func (c mapCarrier) Get(key string) string { return c[key] }
func (c mapCarrier) Set(key, value string) { c[key] = value }
func (c mapCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for k := range c {
		keys = append(keys, k)
	}
	return keys
}

var _ propagation.TextMapCarrier = mapCarrier{}
