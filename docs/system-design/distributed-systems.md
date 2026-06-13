# Distributed Systems Concepts — Mapped to This Codebase

> Each section pairs the *concept* (one or two sentences) with *where and how it shows up here* (file/component). The goal is to show that the theory is actually implemented, not just cited.

- [CAP Theorem & Where We Sit](#cap-theorem--where-we-sit)
- [Consistency Models](#consistency-models)
- [Eventual Consistency](#eventual-consistency)
- [Idempotency](#idempotency)
- [Retries, Exponential Backoff & Jitter](#retries-exponential-backoff--jitter)
- [Dead-Letter Queues](#dead-letter-queues)
- [Distributed Tracing](#distributed-tracing)
- [Service Discovery](#service-discovery)
- [Circuit Breakers](#circuit-breakers)
- [Rate Limiting](#rate-limiting)
- [Bulkheads](#bulkheads)
- [Sagas](#sagas)
- [Transactional Outbox](#transactional-outbox)
- [Transaction Patterns](#transaction-patterns)
- [CQRS-Readiness](#cqrs-readiness)
- [Event-Sourcing-Readiness](#event-sourcing-readiness)

## CAP Theorem & Where We Sit

**Concept:** Under a network partition a distributed system can preserve either consistency (C) or availability (A), not both; outside partitions you also trade consistency for latency (PACELC).

**Here:** The write path is **CP** — a user write is a single ACID PostgreSQL transaction (`services/user/internal/adapter/outbound/postgres/repository.go`); if the primary is unreachable the write fails rather than risk divergence. The read and event paths lean **AP/eventual** — Redis cache-aside (`rediscache/cache.go`) and Kafka consumers (`notification`, `audit`) keep serving/processing slightly stale data during partitions. PACELC: even without partitions we accept staleness (Else, Latency) by reading from cache and replicas to cut latency.

## Consistency Models

**Concept:** A spectrum from strong (every read sees the latest write) to eventual (reads converge over time).

**Here:** **Strong consistency** within a single aggregate write — the `users` row and its `outbox` row commit atomically. **Read-your-writes** is *not* guaranteed against the cache: after a write the app invalidates/updates the cache entry in `app/service.go`, but a read served from a stale replica or a not-yet-invalidated cache is eventually consistent. Across services, consumers reach a consistent view only after the event is delivered and processed.

## Eventual Consistency

**Concept:** Replicas/consumers temporarily diverge but converge once updates propagate.

**Here:** `notification` and `audit` are eventually consistent projections of user state, fed asynchronously from `user.events.v1`. The Redis cache is an eventually-consistent read cache governed by `CACHE_TTL` (default 5m) and explicit invalidation on write. PostgreSQL read replicas (production) serve eventually-consistent reads with replication lag.

## Idempotency

**Concept:** An operation can be applied multiple times with the same effect as once — essential when delivery is at-least-once.

**Here:** Consumers **dedupe by the CloudEvents `id`** (which equals the outbox row id) before applying an event, so a redelivered `platform.user.created.v1` is processed exactly once per consumer group (`services/notification`, `services/audit`). On the producer side, the relay stamping `published_at` makes re-publishing a no-op for already-published rows. The CloudEvents `id` is set in `services/user/internal/adapter/outbound/kafka/publisher.go` (`ce-id` header + envelope `id`).

## Retries, Exponential Backoff & Jitter

**Concept:** Transient failures are retried with increasing, randomized delays to recover without synchronized retry storms (thundering herd).

**Here:** The **outbox relay** (`postgres/outbox_relay.go`) retries failed publishes by simply leaving `published_at` NULL and re-polling on the next tick (`OUTBOX_POLL_INTERVAL`, default 1s), so a failed broker ack is naturally retried at-least-once. Kafka consumers retry processing with backoff before dead-lettering. The OTLP exporter and gRPC clients use the standard `cenkalti/backoff` / gRPC retry primitives (transitive dependency). At the edge, Istio adds bounded retries with jitter for idempotent calls (configured in `deploy/istio/`).

## Dead-Letter Queues

**Concept:** Messages that repeatedly fail processing are routed to a side channel so the main stream isn't blocked and the failures can be inspected/replayed.

**Here:** Consumers (`notification`, `audit`) bound retry attempts for a poison event and then route it to a dead-letter destination rather than blocking the partition (documented in each service README and the [kafka-consumer-lag runbook](../runbooks/kafka-consumer-lag.md)). Because events carry a stable `id`, DLQ replay is idempotent. Automated replay tooling is on the [roadmap](../../README.md#roadmap).

## Distributed Tracing

**Concept:** A single logical request is stitched into one trace across process boundaries via propagated context.

**Here:** OpenTelemetry instruments HTTP (`pkg/httpx`) and gRPC (`pkg/grpcx`) inbound/outbound, and crucially the Kafka publisher **injects W3C trace context into record headers** (`publisher.go` → `otel.GetTextMapPropagator().Inject(...)`), so consumers *continue the same trace*. One create request shows as a single trace: `gateway → user-service → postgres → kafka → notification/audit`. Exported via OTLP (`OTEL_EXPORTER_OTLP_ENDPOINT`) to the collector → Jaeger. Logs carry the `trace_id` (`pkg/log`) for cross-signal correlation.

## Service Discovery

**Concept:** Services locate each other without hard-coded network addresses.

**Here:** In Kubernetes, discovery is DNS-based via `Service` objects (`deploy/k8s`, `deploy/helm/platform-service/templates/service.yaml`); the gateway targets the user-service by its in-cluster DNS name (`USER_SERVICE_URL`). Istio augments this with mesh-aware load balancing and endpoint health (`deploy/istio/`). Locally, docker-compose service names resolve via the compose network.

## Circuit Breakers

**Concept:** Stop sending traffic to a failing dependency to let it recover and to fail fast for callers.

**Here:** Implemented at the mesh layer via **Istio `DestinationRule` outlier detection** (`deploy/istio/`): endpoints returning consecutive 5xx/connection errors are ejected from the load-balancing pool for a cool-down window, which is a circuit breaker per endpoint. This keeps the breaker out of application code while still protecting the user-service and its datastores.

## Rate Limiting

**Concept:** Cap request rate to protect capacity and ensure fairness.

**Here:** Two layers. **Edge** — the gateway applies per-client token-bucket rate limiting (`RATE_LIMIT_RPS`/`RATE_LIMIT_BURST`). **Per-pod** — the user-service router installs `httpx.RateLimit(...)` middleware (`services/user/internal/adapter/inbound/http/router.go`) as a backstop so a single pod can't be overwhelmed even if it bypasses the edge. Built on `golang.org/x/time/rate`.

## Bulkheads

**Concept:** Isolate resources so a failure or saturation in one area can't sink the whole ship.

**Here:** Several. The **PostgreSQL pool** is bounded (`POSTGRES_MAX_CONNS`) so a slow query can't exhaust all connections platform-wide. **Kafka partitions + consumer groups** isolate consumers — a slow `audit` consumer doesn't slow `notification` (separate groups). **Separate admin port** (`:9091`) isolates health/metrics/pprof from public traffic so probes still respond under load. **Per-service deployments + Istio** isolate failure domains. HPA-bounded replica counts cap blast radius.

## Sagas

**Concept:** A long-running business process spanning multiple services, coordinated by events with compensating actions instead of a distributed lock/2PC.

**Here:** The fan-out from a user write *is* a choreographed saga primitive: the user-service emits `platform.user.created.v1`; `notification` and `audit` react independently; if a downstream step must compensate (e.g. a failed welcome flow), it emits its own event rather than rolling back the original write. The platform is choreography-based (event-driven) rather than orchestration-based; the outbox guarantees the saga's first step is durably recorded.

## Transactional Outbox

**Concept:** To avoid the dual-write problem (DB commit succeeds but message publish fails, or vice-versa), write the event to an `outbox` table in the *same* DB transaction as the state change, then publish asynchronously from that table.

**Here:** The repository writes the `users` row **and** the `outbox` row in **one transaction** (`postgres/repository.go`). A relay (`postgres/outbox_relay.go`) polls unpublished rows with `FOR UPDATE SKIP LOCKED` (safe for concurrent relays/pods), publishes the CloudEvents envelope to `user.events.v1` (`kafka/publisher.go`), and only then stamps `published_at`. This yields **at-least-once** delivery with **zero dual-write inconsistency**. Schema: `services/user/migrations/0002_create_outbox.up.sql`. See [ADR-0003](../adr/0003-transactional-outbox.md).

## Transaction Patterns

**Concept:** How atomicity is achieved across data that may live in different systems.

**Here:** We deliberately avoid distributed transactions (2PC) between PostgreSQL and Kafka — they are slow, fragile, and reduce availability. Instead we use a **single local ACID transaction** for the only thing that must be atomic (state + event), and bridge to Kafka with the outbox relay (an eventual, retried, idempotent step). This is the canonical "local transaction + outbox" pattern. Reads use no transaction (cache-aside, single-row fetch). Pagination uses keyset/seek (`(created_at DESC, id DESC)` index) rather than `OFFSET` for stable, index-only paging.

## CQRS-Readiness

**Concept:** Command Query Responsibility Segregation separates the write model from one or more optimized read models.

**Here:** The hexagonal split already separates commands (`app.Create/Update/Delete`) from queries (`app.Get/List`), and reads go through a cache-aside path distinct from the write path. Because every state change is published to `user.events.v1`, a dedicated **read model** (e.g. a denormalized search projection, or a per-tenant materialized view) can subscribe to the event stream and be added *without touching the write path*. The seams exist; the projection is not yet built (see [roadmap](../../README.md#roadmap)).

## Event-Sourcing-Readiness

**Concept:** Persist state as an ordered log of events and derive current state by replaying them, rather than storing only the latest state.

**Here:** The platform is **event-emitting**, not fully event-sourced — `users` stores current state, and the outbox/Kafka log records change events. But the building blocks are present: versioned event types (`platform.user.*.v1`), per-aggregate ordering (Kafka keyed by user id), and a durable, replayable Kafka log. Moving to true event sourcing would mean making the event log the source of truth and treating `users` as a projection — an evolution the current design accommodates rather than blocks.
