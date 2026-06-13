# High-Level Design (HLD)

> Scope: the `go-microservices-production-template` platform — a reference identity/user-management system built to demonstrate production microservice architecture. This document states the problem, requirements, targets, capacity math, and the key decisions, linking each to its ADR.

- [1. Business Context](#1-business-context)
- [2. Functional Requirements](#2-functional-requirements)
- [3. Non-Functional Requirements](#3-non-functional-requirements)
- [4. Scalability, Reliability, Availability & Security Goals](#4-scalability-reliability-availability--security-goals)
- [5. Back-of-the-Envelope Capacity Estimates](#5-back-of-the-envelope-capacity-estimates)
- [6. High-Level Architecture](#6-high-level-architecture)
- [7. Key Design Decisions](#7-key-design-decisions)
- [8. Data Model](#8-data-model)
- [9. API Surface](#9-api-surface)
- [10. Open Questions / Out of Scope](#10-open-questions--out-of-scope)

## 1. Business Context

The platform manages **user identities** as the canonical example domain. A user is created, read, updated (renamed, re-emailed, status changes, role changes), and deleted. Every state change must reliably notify downstream consumers — for example a `notification` service (welcome emails, lifecycle messages) and an `audit` service (immutable compliance log) — without coupling those consumers to the write path.

The user domain was chosen because it exercises every interesting distributed-systems problem in a small surface: unique constraints, validation invariants, secret handling (passwords), read-heavy access patterns (cache-aside), reliable event emission (outbox), idempotent fan-out consumption, and authz (RBAC). The same skeleton generalizes to orders, accounts, catalog items, etc.

**Actors:**
- **API clients** — call the REST API through the gateway with a JWT bearer token.
- **Internal services** — call the user-service over gRPC.
- **Event consumers** — `notification` and `audit` subscribe to `user.events.v1`.
- **Operators/SREs** — run, observe, and respond to alerts via the [runbooks](../runbooks/README.md).

## 2. Functional Requirements

| ID | Requirement |
| --- | --- |
| FR-1 | Create a user with a unique, validated email, a display name, a (hashed) password, and roles. |
| FR-2 | Retrieve a user by id (cache-aside; cached projection never contains the password hash). |
| FR-3 | List users with keyset (cursor) pagination, ordering, and a text query filter. |
| FR-4 | Update a user (email, name, status, roles) enforcing domain invariants. |
| FR-5 | Delete a user. |
| FR-6 | Emit a versioned domain event for every create/update/delete, reliably and at-least-once. |
| FR-7 | Fan out each event to multiple independent consumers without producer coupling. |
| FR-8 | Authenticate every request (JWT) and authorize by permission (`users:read`, `users:write`). |
| FR-9 | Expose the API over both REST (edge clients) and gRPC (internal services). |
| FR-10 | Provide liveness/readiness/startup health and Prometheus metrics on an admin port. |

## 3. Non-Functional Requirements

Concrete, testable targets. These drive the SLOs, capacity math, and alert thresholds.

| Category | Target |
| --- | --- |
| Availability | 99.9% monthly for read paths (≈ 43m 49s downtime/month error budget) |
| Read latency | p95 < 200 ms, p99 < 500 ms (cache hit << this) |
| Write latency | p95 < 400 ms, p99 < 800 ms (includes DB tx + outbox insert) |
| Event delivery | At-least-once; end-to-end producer→consumer p95 < 5 s under normal load |
| Event loss | Zero acknowledged events lost (outbox guarantees durability before publish) |
| Throughput (per pod) | ≥ 500 read RPS, ≥ 150 write RPS at target latency (illustrative baseline) |
| Durability | RPO ≤ 5 min (PostgreSQL PITR), RTO ≤ 30 min (see [DR guide](../guides/disaster-recovery.md)) |
| Consistency | Strong for single-aggregate writes; eventual for read replicas, cache, and consumers |
| Security | TLS in transit (mTLS internal), encryption at rest, least-privilege RBAC + IAM |
| Observability | 100% of requests traced (sampled in prod), RED metrics, structured logs, SLO alerts |
| Deployability | Zero-downtime rolling deploys; canary/blue-green capable via Istio |
| Portability | 12-factor config; runs identically on laptop (compose) and EKS |

> The throughput numbers are *design baselines for capacity planning*, not measured benchmarks. Treat them as the assumptions behind §5; validate with the k6 scripts in `test/load/`.

## 4. Scalability, Reliability, Availability & Security Goals

**Scalability** — All services are stateless and scale horizontally behind the gateway. Reads scale through Redis cache-aside and PostgreSQL read replicas; writes scale through sharding by user id / tenant; events scale through Kafka partitioning. Full tiered plan: [scalability.md](scalability.md).

**Reliability** — No dual-write inconsistency: state and events commit in one transaction (outbox). Consumers are idempotent (dedupe by CloudEvents `id`) and retry with backoff; poison messages go to a dead-letter path. Graceful shutdown drains in-flight work.

**Availability** — Multiple replicas per service, readiness gating during deploys, Istio outlier-detection circuit breaking to shed unhealthy endpoints, and HPA on CPU/RPS. Datastores are managed (RDS Multi-AZ, ElastiCache, MSK) with automated failover.

**Security** — Defense in depth: JWT validation at the edge *and* the service, RBAC permission checks, mTLS (Istio `STRICT`), default-deny `NetworkPolicy`, distroless non-root containers, secrets from a manager (not env files), and a scanned/signed supply chain. See [security/README.md](../security/README.md).

## 5. Back-of-the-Envelope Capacity Estimates

Assume a mature deployment at **1,000,000 registered users**.

**Storage (PostgreSQL):**
- A `users` row ≈ 0.5 KB (id, email, name, bcrypt hash, status, roles array, timestamps).
- 1M users × 0.5 KB ≈ **0.5 GB** of row data; with indexes and bloat budget ≈ **1.5 GB**. Trivially fits a single primary; sharding is a throughput, not a storage, decision until ~10M+.

**Read traffic:**
- Assume 10% of users active daily, each generating ~20 reads → 2M reads/day ≈ **~23 read RPS average**, with peaks ~5–10× → **~200 RPS peak**.
- With an 80–90% cache hit ratio (Redis), PostgreSQL sees only ~20–40 read RPS — comfortable for one primary + one replica.

**Write traffic:**
- Profile changes are rare: assume ~1 write per active user per day → 100K writes/day ≈ **~1.2 write RPS average**, peak ~10 RPS. Each write = 1 small tx (users + outbox insert).

**Event volume:**
- One event per write → ~100K events/day ≈ **~1.2 events/s average**. Each CloudEvents envelope ≈ 1 KB. Kafka throughput is a non-issue at this scale; a single partition would suffice, but we partition for ordering/parallelism headroom.

**Cache (Redis):**
- Cache hot users only — say top 100K users × ~0.5 KB projection ≈ **~50 MB**, well under a small ElastiCache node.

**Connections:**
- `POSTGRES_MAX_CONNS=20` per pod (default). With N pods, total = 20N; keep 20N comfortably under the RDS `max_connections` (use PgBouncer when 20N approaches the limit — see [scaling guide](../guides/scaling.md)).

**Takeaway:** at 1M users the system is *read-dominated and small*. The hard problems are latency, correctness of eventing, and operability — not raw volume. Volume becomes the driver only at the 10M tier (see [scalability.md](scalability.md)).

## 6. High-Level Architecture

```mermaid
flowchart LR
    Client([API Client]) -->|HTTPS + JWT| GW[gateway :8000]
    GW -->|REST/gRPC| US[user-service]
    US -->|pgx: entity + outbox in 1 tx| PG[(PostgreSQL)]
    US -->|cache-aside| RD[(Redis)]
    PG -. relay: FOR UPDATE SKIP LOCKED .-> US
    US -->|publish CloudEvents| K[(Kafka<br/>user.events.v1)]
    K -->|group: notification| N[notification]
    K -->|group: audit| A[audit]
    US -. OTLP / metrics / logs .-> OBS[(Observability)]
```

Detailed C4, component (hexagon), deployment, mesh, request-lifecycle, and event-flow diagrams: [../architecture/diagrams.md](../architecture/diagrams.md).

## 7. Key Design Decisions

Each decision is recorded as an ADR with full context, alternatives, and consequences.

| Decision | Summary | ADR |
| --- | --- | --- |
| Hexagonal architecture | Domain imports zero infra; dependencies point inward via ports/adapters | [0001](../adr/0001-hexagonal-architecture.md) |
| Single-module monorepo | One `go.mod`; shared `pkg/`; split criteria documented | [0002](../adr/0002-monorepo-single-module.md) |
| Transactional outbox | State + event in one tx; relay publishes; no dual-write | [0003](../adr/0003-transactional-outbox.md) |
| Observability split | OTel for traces, Prometheus for metrics, slog/Loki for logs | [0004](../adr/0004-observability-stack.md) |
| REST + gRPC | REST at the edge, gRPC internally | [0005](../adr/0005-rest-and-grpc.md) |
| Kafka backbone | Durable, partitioned, replayable event log | [0006](../adr/0006-kafka-event-backbone.md) |
| AWS EKS | Kubernetes on EKS over ECS/serverless | [0007](../adr/0007-aws-eks.md) |
| JWT + RBAC | Stateless HS256 now, OIDC/RS256-ready | [0008](../adr/0008-jwt-rbac-auth.md) |

## 8. Data Model

Two tables, both owned by the user-service and created by embedded migrations (`services/user/migrations/`).

**`users`** — the User aggregate's persistent state.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | UUID PK | |
| `email` | TEXT | unique (`users_email_uniq`), app normalizes to lowercase |
| `full_name` | TEXT | 1–256 chars (domain invariant) |
| `password_hash` | TEXT | bcrypt; never cached, never logged |
| `status` | TEXT | `active` / `suspended` / `deactivated` |
| `roles` | TEXT[] | non-empty, deduped |
| `created_at`, `updated_at` | TIMESTAMPTZ | composite index `(created_at DESC, id DESC)` supports keyset pagination |

**`outbox`** — domain events staged transactionally.

| Column | Type | Notes |
| --- | --- | --- |
| `id` | UUID PK | also the CloudEvents `id` used for consumer idempotency |
| `aggregate_type`, `aggregate_id` | TEXT | `user` + user id |
| `event_type` | TEXT | `platform.user.{created,updated,deleted}.v1` |
| `payload` | JSONB | event body |
| `created_at` | TIMESTAMPTZ | |
| `published_at` | TIMESTAMPTZ NULL | partial index `WHERE published_at IS NULL` keeps the relay scan tiny |

The relay selects unpublished rows with `FOR UPDATE SKIP LOCKED`, publishes to Kafka, then stamps `published_at`. See [distributed-systems.md](distributed-systems.md#transactional-outbox) and [ADR-0003](../adr/0003-transactional-outbox.md).

## 9. API Surface

**REST (edge, via gateway → user-service, base `/api/v1/users`):**

| Method | Path | Permission | Notes |
| --- | --- | --- | --- |
| POST | `/api/v1/users` | `users:write` | returns 201 + `Location` header |
| GET | `/api/v1/users` | `users:read` | `?page_size=&order=&q=&page_token=` keyset pagination |
| GET | `/api/v1/users/{id}` | `users:read` | cache-aside |
| PATCH | `/api/v1/users/{id}` | `users:write` | partial update |
| DELETE | `/api/v1/users/{id}` | `users:write` | returns 204 |

**gRPC (internal):** `platform.user.v1.UserService`, shared types in `platform.common.v1`. Defined in `api/proto/`, generated into `api/gen/go`.

**Gateway dev endpoint:** `POST /auth/token` (non-prod only) mints a JWT from `{subject, email, roles, permissions}`.

## 10. Open Questions / Out of Scope

- **External IdP integration** — the dev token endpoint stands in for a real OIDC provider; production wiring (JWKS, token exchange) is on the [roadmap](../../README.md#roadmap).
- **CQRS read model** — the event log makes a denormalized read projection possible without restructuring writes; not yet built.
- **Multi-tenancy** — sharding by tenant is described in [scalability.md](scalability.md) but the schema is single-tenant today.
- **Schema registry** — events are JSON CloudEvents; a registry + Protobuf payloads would harden contracts.
