# ADR-0003: Transactional Outbox for Reliable Event Publishing

- **Status:** accepted
- **Date:** 2026-06-08
- **Deciders:** Platform engineering
- **Tags:** data, eventing, reliability

## Context and Problem Statement

A user write must (a) persist state in PostgreSQL and (b) publish a domain event to Kafka. Doing these as two independent operations is the **dual-write problem**: if the DB commit succeeds but the publish fails (or vice-versa), state and events diverge — lost notifications, missing audit records, or phantom events. We need a mechanism that guarantees the event is published **if and only if** the state change committed, without sacrificing availability.

## Decision Drivers

- Zero acknowledged-event loss (NFR).
- No divergence between persisted state and emitted events.
- Avoid the availability/latency penalty and operational fragility of distributed transactions.
- Keep the write path within a single ACID boundary.

## Considered Options

1. **Transactional outbox + relay** — write state + event in one local tx; a poller publishes from the outbox.
2. **Two-phase commit (XA / 2PC)** across PostgreSQL and Kafka.
3. **Change Data Capture (CDC)** — Debezium tails the WAL and publishes changes.
4. **Best-effort dual write** — write DB, then publish, hope both succeed.

## Decision Outcome

Chosen option: **transactional outbox + relay**.

- The Postgres repository (`services/user/internal/adapter/outbound/postgres/repository.go`) writes the `users` row **and** an `outbox` row in **one transaction**.
- A relay (`postgres/outbox_relay.go`) polls unpublished rows every `OUTBOX_POLL_INTERVAL` (default 1s) using `SELECT ... WHERE published_at IS NULL FOR UPDATE SKIP LOCKED` (safe for concurrent relays/pods), publishes a CloudEvents envelope to `user.events.v1` via the Kafka publisher (`kafka/publisher.go`), and only then stamps `published_at`.
- Delivery is **at-least-once**; consumers are idempotent (dedupe by CloudEvents `id`).
- A partial index (`WHERE published_at IS NULL`) keeps the relay's scan cheap as the table grows.

### Consequences

**Positive**
- No dual-write inconsistency: the event is durable in the same commit as the state.
- High availability: Kafka being down only delays publication; writes still succeed.
- Trace context is propagated through Kafka headers, so the publish is part of the same distributed trace.
- Simple to operate and reason about; no extra infrastructure beyond the DB and Kafka we already run.

**Negative / Trade-offs**
- At-least-once means duplicates are possible → consumers **must** be idempotent.
- Polling adds publish latency (bounded by the poll interval) and small constant DB load.
- The outbox table needs periodic pruning of published rows.

**Neutral / Follow-ups**
- The relay could later be replaced by CDC (Debezium) reading the same outbox table — the "outbox + CDC" hybrid — if we want to remove polling without changing the write contract.
- Outbox retention/pruning policy is an ops concern (see [outbox-backlog runbook](../runbooks/outbox-backlog.md)).

## Pros and Cons of the Options

### Outbox + relay
- Good: one ACID boundary, no event loss, HA, simple stack.
- Bad: at-least-once duplicates, polling latency, table maintenance.

### 2PC / XA
- Good: atomic across systems.
- Bad: Kafka has no first-class XA story; blocking, latency-heavy, reduces availability (a coordinator/participant failure can leave in-doubt transactions). Rejected.

### CDC (Debezium)
- Good: no app-side polling; publishes straight from the WAL.
- Bad: extra infrastructure (connectors, schema handling), the "publish exactly what changed" semantics can be coarser than domain events, and it couples event shape to table shape. Good evolution, heavier to start.

### Best-effort dual write
- Good: trivial.
- Bad: precisely the dual-write problem we must avoid. Rejected.

## Links

- Schema: `services/user/migrations/0002_create_outbox.up.sql`.
- Concept mapping: [distributed-systems.md → Transactional Outbox](../system-design/distributed-systems.md#transactional-outbox).
- Event-flow diagram: [diagrams.md](../architecture/diagrams.md#event-flow).
- Event backbone choice: [ADR-0006](0006-kafka-event-backbone.md).
