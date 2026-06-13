# Scalability — How the Architecture Evolves

> How this platform grows from a single replica to 10M users *without a rewrite*. Each tier lists what changes and what it costs (money and operational complexity). For day-to-day knobs, see the operational [scaling guide](../guides/scaling.md).

- [Scaling Principles](#scaling-principles)
- [Tiered Evolution (1K → 10M)](#tiered-evolution-1k--10m)
- [Horizontal Scaling](#horizontal-scaling)
- [Read Replicas](#read-replicas)
- [Sharding Strategy](#sharding-strategy)
- [Caching Strategy & Invalidation](#caching-strategy--invalidation)
- [Kafka Partitioning](#kafka-partitioning)
- [Multi-Region: Active-Passive → Active-Active](#multi-region-active-passive--active-active)
- [Data Residency](#data-residency)
- [Cost / Complexity Trade-offs](#cost--complexity-trade-offs)

## Scaling Principles

1. **Stateless services scale horizontally.** All four services hold no per-request state; capacity is `replicas × per-pod throughput`. HPA adds replicas.
2. **Push reads off the primary.** Cache-aside (Redis) first, then read replicas. Most user traffic is reads (see [HLD capacity](hld.md#5-back-of-the-envelope-capacity-estimates)).
3. **Partition for parallelism and ordering.** Kafka partitions bound consumer parallelism; the per-user key preserves ordering within a partition.
4. **Shard writes only when forced.** Sharding adds real complexity; defer it until a single primary's write/connection ceiling is the actual bottleneck.
5. **Move state to managed services.** RDS, ElastiCache, MSK absorb the hard scaling/HA work.

## Tiered Evolution (1K → 10M)

| Tier | Compute | PostgreSQL | Redis | Kafka | Region | Primary concern |
| --- | --- | --- | --- | --- | --- | --- |
| **1K users** | 1–2 replicas/service, single small node group | 1 primary (Multi-AZ) | optional / 1 small node | 1 broker dev, 3 in MSK | Single region, single AZ ok for dev | Get it running, correct |
| **100K users** | HPA 2–6 replicas, dedicated node group | 1 primary + 1 read replica | 1 cache cluster | 3 brokers, topic 3–6 partitions | Single region, Multi-AZ | Latency SLOs, cache hit ratio |
| **1M users** | HPA 4–20 replicas; PgBouncer in front of RDS | 1 primary + 2 read replicas; PgBouncer pooling | clustered/replicated cache | 3–6 brokers, 12+ partitions | Single region, Multi-AZ + cross-AZ HA | Connection ceiling, replica lag, burn-rate alerts |
| **10M users** | HPA per-shard pools; multiple node groups | **Sharded** by user id / tenant (N primaries), each with replicas | sharded cache fleet | partitions scaled to consumer fleet; tiered storage | Active-passive → active-active multi-region | Sharding, multi-region consistency, cost control |

## Horizontal Scaling

Services are stateless, so scaling is "add replicas." The Helm chart ships an HPA (`deploy/helm/platform-service/templates/hpa.yaml`); Kustomize overlays set per-environment replica floors/ceilings (`deploy/k8s/overlays/`). Scale on CPU initially, then on a custom metric (RPS or p99 latency from Prometheus) once traffic shape is understood. The gateway and consumers scale the same way — note that **consumer parallelism is capped by Kafka partition count**, so scale partitions and consumers together (see below).

## Read Replicas

Reads dominate. Once a single PostgreSQL primary's read CPU is the bottleneck (after caching), add **read replicas** and route `Get`/`List` to them. The application already separates read and write paths (CQRS-leaning, see [distributed-systems.md](distributed-systems.md#cqrs-readiness)), so introducing a read DSN is localized to the repository wiring. Accept replica lag as eventual consistency for reads; keep strongly-consistent reads (e.g. read-after-write checks) on the primary. Watch `pg_stat_replication` lag and alert on it.

## Sharding Strategy

Shard only at the 10M tier. Two viable keys:

- **By user id (hash/range):** uniform distribution, simple, no tenant concept needed. A consistent-hash or range partitioning of the UUID space maps users to shards. Cross-shard `List` requires scatter-gather + merge (or a separate search index / read model).
- **By tenant:** if the product is multi-tenant, shard by tenant id so each tenant's data is colocated (better cache locality, simpler data residency, per-tenant blast radius). Large tenants may need their own shard ("noisy neighbor" isolation).

The UUID primary key and the absence of cross-user foreign keys make either approach feasible without a schema redesign. The outbox is sharded alongside its `users` table (each shard runs its own relay), and Kafka keying by user id keeps per-user ordering intact across shards.

## Caching Strategy & Invalidation

**Pattern:** cache-aside (`services/user/internal/adapter/outbound/rediscache/cache.go`). Reads check Redis, fall through to PostgreSQL on a miss, then populate the cache. The cached projection **omits the password hash** by design.

**Invalidation:** on every write the application invalidates (or refreshes) the affected key in `app/service.go`, and entries expire via `CACHE_TTL` (default 5m) as a safety net against missed invalidations. This bounds staleness even if an invalidation is lost.

**Scaling the cache:** start with a single node; move to a replicated/clustered ElastiCache as the working set or QPS grows. Key by user id; consider a short negative-cache TTL for not-found to absorb lookups of deleted users. Guard against cache stampede on hot keys with single-flight / jittered TTLs at higher tiers.

## Kafka Partitioning

The event backbone scales by **partition count** on `user.events.v1`. Events are **keyed by user id**, so:
- All events for a given user land on the same partition → **per-user ordering preserved**.
- Consumer parallelism within a group ≤ partition count.

To scale consumers, **increase partitions first, then add consumer instances** (each service is its own consumer group, so `notification` and `audit` scale independently). Repartitioning changes key→partition mapping, so size partitions generously up front (12+ at the 1M tier) to avoid reshuffling. Long retention + replay enables new consumers (e.g. a CQRS read model) to backfill from history.

## Multi-Region: Active-Passive → Active-Active

**Active-passive (DR-first, 10M tier entry):** one primary region serves all traffic; a standby region holds replicated state (RDS cross-region read replica / snapshots, Kafka MirrorMaker, Redis warmed on failover). Failover is a promotion + DNS/Route53 switch. Meets the [DR](../guides/disaster-recovery.md) RTO/RPO with bounded cost. This is the recommended starting point.

**Active-active (advanced):** both regions serve writes. This requires solving write conflicts. Practical approaches that fit this design:
- **Partition ownership** — shard users by region (home-region routing); each user's writes always go to their home region, so there are no conflicts, only cross-region reads/replication. This composes naturally with the sharding strategy above.
- **Conflict resolution** — if any region can write any user, you need CRDTs or last-writer-wins with vector clocks; expensive and rarely worth it for user profiles. Prefer partition ownership.

Kafka spans regions via MirrorMaker 2; consumers in each region process locally. Active-active roughly doubles infrastructure cost and significantly raises operational complexity.

## Data Residency

When users must be stored in a specific jurisdiction, residency is satisfied by the **shard-by-tenant/region** strategy: route a user's data (and their Kafka partition/topic) to the region matching their residency requirement, and keep that region's datastores in-jurisdiction. The home-region routing of active-active is the same mechanism. Tag PII fields and ensure backups (RDS snapshots, Kafka mirrors) stay in-region.

## Cost / Complexity Trade-offs

| Move | Buys you | Costs you |
| --- | --- | --- |
| Add replicas (HPA) | Throughput, availability | Linear compute $; cheap, low complexity |
| Add Redis caching | Lower read latency, less DB load | Cache infra + invalidation correctness |
| Add read replicas | Read throughput | Replica $; replica-lag reasoning |
| Add PgBouncer | Connection scaling | One more component to run/monitor |
| Increase Kafka partitions | Consumer parallelism | Hard to reduce later; rebalance churn |
| Shard the database | Write throughput, residency | Big complexity jump: routing, cross-shard queries, ops |
| Active-passive multi-region | Disaster survivability | ~1.3–1.5× infra $; failover runbook discipline |
| Active-active multi-region | Regional low latency + HA | ~2× infra $; conflict handling, hardest ops |

**Rule of thumb:** spend complexity in this order — replicas → cache → read replicas → connection pooling → partitions → sharding → multi-region. Each step should be justified by an SLO breach or a measured ceiling, captured in an [ADR](../adr/), not adopted speculatively.
