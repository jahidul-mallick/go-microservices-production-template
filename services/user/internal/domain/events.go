package domain

import (
	"time"

	"github.com/google/uuid"
)

// EventType identifies a domain event. Names are versioned so consumers can
// evolve independently (a v2 schema is a new type, not a mutation of v1).
type EventType string

// User domain event types (versioned; consumers evolve independently).
const (
	EventUserCreated EventType = "platform.user.created.v1"
	EventUserUpdated EventType = "platform.user.updated.v1"
	EventUserDeleted EventType = "platform.user.deleted.v1"
)

// AggregateType groups events by the aggregate that produced them.
const AggregateType = "user"

// OutboxEvent is a domain event staged for reliable publication via the
// transactional outbox. It is written to the outbox table in the SAME database
// transaction as the aggregate change, guaranteeing the event is persisted iff
// the state change is — no dual-write inconsistency. A separate relay then
// publishes it to Kafka at-least-once. See docs/system-design/event-flow.md.
type OutboxEvent struct {
	ID            uuid.UUID
	AggregateType string
	AggregateID   string
	Type          EventType
	Payload       []byte // JSON-encoded event body (CloudEvents-style)
	CreatedAt     time.Time
}

// NewOutboxEvent builds an outbox record for an aggregate change.
func NewOutboxEvent(t EventType, aggregateID string, payload []byte) OutboxEvent {
	return OutboxEvent{
		ID:            uuid.New(),
		AggregateType: AggregateType,
		AggregateID:   aggregateID,
		Type:          t,
		Payload:       payload,
		CreatedAt:     time.Now().UTC(),
	}
}
