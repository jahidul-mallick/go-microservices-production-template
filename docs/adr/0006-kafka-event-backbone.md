# ADR-0006: Kafka as the Event Backbone

- **Status:** accepted
- **Date:** 2026-06-08
- **Deciders:** Platform engineering
- **Tags:** eventing, data

## Context and Problem Statement

Domain events from the user-service must fan out to multiple independent consumers (`notification`, `audit`) reliably, in per-user order, with the ability to add new consumers later and replay history (e.g. to backfill a future read model). We need to choose the messaging substrate behind the [transactional outbox](0003-transactional-outbox.md).

## Decision Drivers

- **Fan-out** to multiple independent subscribers without producer coupling.
- **Durability + replay** of the event history (for new consumers / backfills / audits).
- **Ordering** per entity (per-user) for correct state derivation.
- **Horizontal scalability** of both producers and consumers (partitioning).

## Considered Options

1. **Apache Kafka** (log-based broker; consumer groups; partitions; retention).
2. **RabbitMQ** (AMQP broker; queues + exchanges).
3. **AWS SQS/SNS** (managed queue + pub/sub).

## Decision Outcome

Chosen option: **Apache Kafka** (client: `franz-go`).

- Single topic `user.events.v1`; events **keyed by user id** so all events for a user share a partition → **per-user ordering**.
- **Fan-out via consumer groups:** `notification` and `audit` each have their own group, so both receive every event independently (`KAFKA_CONSUMER_GROUP` per service).
- **Replay:** Kafka's retained log lets a new consumer (e.g. a CQRS read model) start from the beginning and backfill.
- The platform `pkg/kafka` wraps franz-go for producer, consumer, and admin.

### Consequences

**Positive**
- True fan-out + replay are first-class (a log, not a queue): adding `audit` didn't change the producer or `notification`.
- Partitioning gives independent scaling of consumer parallelism while preserving per-key order.
- Long retention supports event-sourcing-readiness and audits.
- At-least-once + idempotent consumers compose cleanly with the outbox.

**Negative / Trade-offs**
- Kafka is operationally heavier than a simple queue (brokers, partitions, rebalancing); mitigated by managed MSK in production.
- At-least-once requires idempotent consumers (dedupe by CloudEvents `id`).
- Partition count is hard to reduce later — size it with headroom.

**Neutral / Follow-ups**
- A schema registry + Protobuf event payloads would harden contracts beyond CloudEvents JSON (roadmap).
- Cross-region replication via MirrorMaker 2 (see [DR](../guides/disaster-recovery.md)).

## Pros and Cons of the Options

### Kafka
- Good: log semantics → fan-out + replay + ordering + scale.
- Bad: ops complexity; partition sizing is sticky.

### RabbitMQ
- Good: simpler to run; flexible routing; mature.
- Bad: queues are consumed-and-gone — replay/backfill and a durable event log aren't native; fan-out needs per-consumer queues; weaker story for high-throughput partitioned ordering.

### SQS/SNS
- Good: fully managed, zero ops, cheap at low volume.
- Bad: limited/no long-term replay; ordering only via FIFO queues with throughput caps; SNS→SQS fan-out works but lacks a replayable log and partitioned consumer-group semantics. Couples us to AWS.

## Links

- Producer adapter: `services/user/internal/adapter/outbound/kafka/publisher.go`.
- Consumers: `services/notification`, `services/audit`.
- Reliability mechanism: [ADR-0003 outbox](0003-transactional-outbox.md).
- Event-flow diagram: [diagrams.md](../architecture/diagrams.md#event-flow).
