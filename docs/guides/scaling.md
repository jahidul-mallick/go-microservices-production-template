# Operational Scaling Playbook

> Practical knobs for scaling the running platform. This is the *how-to-turn-the-dials* companion to the strategic [scalability.md](../system-design/scalability.md) (which covers the 1K→10M architectural evolution). Use this when an SLO is under pressure or you're provisioning a new tier.

- [Decision Order](#decision-order)
- [HPA Tuning](#hpa-tuning)
- [Connection Pool Sizing](#connection-pool-sizing)
- [Kafka Partitions & Consumers](#kafka-partitions--consumers)
- [Read Replicas](#read-replicas)
- [Caching](#caching)
- [Outbox Relay Throughput](#outbox-relay-throughput)
- [Verification](#verification)

## Decision Order

Spend complexity in this order; each step should be justified by a measured ceiling or an SLO breach, not speculation:

> **replicas → cache → read replicas → connection pooling (PgBouncer) → Kafka partitions → sharding → multi-region**

The cost/complexity trade-off table is in [scalability.md](../system-design/scalability.md#cost--complexity-trade-offs).

## HPA Tuning

The Helm chart ships an HPA (`deploy/helm/platform-service/templates/hpa.yaml`); overlays set per-env replica bounds (`deploy/k8s/overlays/`).

- **Start on CPU** (e.g. target 60–70% utilization). Simple and robust.
- **Graduate to a custom metric** once traffic shape is known — RPS or p99 latency from Prometheus (via the Prometheus Adapter). Scaling on `http_server_requests_total` rate tracks load more directly than CPU for IO-bound services.
- **Set a sane floor and ceiling.** `minReplicas ≥ 2` for HA (survive a node loss / rolling deploy). `maxReplicas` bounds blast radius and cost (see [runaway-cost](../runbooks/runaway-cost.md)).
- **Mind the downstream.** Scaling pods multiplies DB connections (`replicas × POSTGRES_MAX_CONNS`) and consumer instances. Scale the dependency *before* the consumer (see below).
- **Stabilization windows.** Use scale-down stabilization to avoid flapping under spiky traffic.

## Connection Pool Sizing

PostgreSQL (pgxpool) per pod: `POSTGRES_MAX_CONNS` (default 20), `POSTGRES_MIN_CONNS` (default 2), `POSTGRES_MAX_CONN_LIFETIME` (default 1h).

- **Total server connections = `replicas × POSTGRES_MAX_CONNS`.** Keep this comfortably under RDS `max_connections` (which scales with instance class). Leave headroom for migrations, the relay, admin tools.
- **When `replicas × max_conns` approaches the ceiling**, don't just raise the DB instance — put **PgBouncer** (transaction pooling) in front so many app connections multiplex onto few server connections. This is the standard fix at the 1M-user tier.
- **`MAX_CONN_LIFETIME`** ensures connections recycle after a failover (so the pool migrates onto the new writer endpoint — see [database-failover](../runbooks/database-failover.md)).
- **Right-size, don't oversize:** more connections ≠ more throughput once you exceed the DB's effective parallelism; it just adds contention. Size to ~ (cores × small multiple) at the DB, distributed across pods.

## Kafka Partitions & Consumers

The event backbone scales by partition count on `user.events.v1`.

- **Consumer parallelism within a group ≤ partition count.** To process faster, add consumer replicas up to the partition count; beyond that, **increase partitions first, then add consumers.**
- **`notification` and `audit` are independent groups** — scale them separately based on each one's lag.
- **Partition count is sticky:** increasing it changes key→partition mapping (re-distributes ordering boundaries) and you can't easily decrease it. Size with headroom (12+ at the 1M tier per [scalability.md](../system-design/scalability.md)).
- **Ordering:** events are keyed by user id, so per-user order is preserved within a partition regardless of consumer count. Don't break the key.
- Watch consumer lag and rebalance frequency; tune `max.poll.interval` if processing per poll is slow. See [kafka-consumer-lag](../runbooks/kafka-consumer-lag.md).

## Read Replicas

When the primary's read CPU is the bottleneck *after* caching:

- Add an RDS read replica and route `Get`/`List` to a read DSN (the read/write split already exists in the app layer; wiring is localized to the repository).
- Accept replica lag as eventual consistency for reads; keep read-after-write checks on the primary.
- **Alert on replication lag** (`pg_stat_replication`); a lagging replica serves stale data.
- Scale replicas horizontally for read fan-out; the primary still handles all writes.

## Caching

Redis cache-aside (`rediscache/cache.go`), `CACHE_TTL` default 5m.

- **Hit ratio is the lever.** Track it; if low, lengthen TTL for stable data or pre-warm hot keys.
- **Invalidate on write** (already done in `app/service.go`); TTL is the backstop for missed invalidations.
- **Scale the cache** from a single node to replicated/clustered ElastiCache as working set / QPS grows.
- **Hot keys / stampede:** at higher tiers, add jittered TTLs and single-flight for very hot users to avoid a thundering-herd refill.
- **Never cache secrets** — the password hash is deliberately excluded from the cached projection.

## Outbox Relay Throughput

If the relay can't keep up with the write rate (`user_outbox_pending_events` rising):

- Increase `OUTBOX_BATCH_SIZE` (default 100) — more rows per poll.
- Decrease `OUTBOX_POLL_INTERVAL` (default 1s) — poll more often (trades a little DB load for lower publish latency).
- Scale user-service replicas — the relay's `FOR UPDATE SKIP LOCKED` poll is **safe for concurrent relays**, so more pods publish in parallel without double-publishing.
- Ensure Kafka has partition headroom to absorb the publish rate.

See [outbox-backlog](../runbooks/outbox-backlog.md) for the incident response.

## Verification

After any scaling change, confirm via the dashboards and load tests:

- Grafana RED + SLO dashboards: error ratio and p99 back under SLO (`job:http_error_ratio:rate5m`, `job:http_latency_p99:rate5m`).
- Outbox/consumer backlogs trend to zero.
- Run `k6 run test/load/users_smoke.js` (and heavier profiles) to validate headroom before declaring done.
- Watch cost after scaling up (see [runaway-cost](../runbooks/runaway-cost.md)).
