# Disaster Recovery (DR) Guide

> RTO/RPO targets, backup/restore procedures per data store, the multi-region failover runbook, and a game-day checklist. Companion to the [DR topology diagram](../architecture/diagrams.md#disaster-recovery-topology) and the [database-failover runbook](../runbooks/database-failover.md).

- [Recovery Objectives](#recovery-objectives)
- [Data Store DR](#data-store-dr)
  - [PostgreSQL (RDS)](#postgresql-rds)
  - [Kafka (MSK)](#kafka-msk)
  - [Redis (ElastiCache)](#redis-elasticache)
- [What Survives What](#what-survives-what)
- [Multi-Region Failover Runbook](#multi-region-failover-runbook)
- [Failback](#failback)
- [Game-Day Checklist](#game-day-checklist)

## Recovery Objectives

**RTO** (Recovery Time Objective) = how long to restore service. **RPO** (Recovery Point Objective) = how much data loss is acceptable.

| Data store | RPO target | RTO target | Mechanism |
| --- | --- | --- | --- |
| PostgreSQL (RDS) | ≤ 5 min | ≤ 30 min | Multi-AZ auto-failover; PITR; cross-region replica |
| Kafka (MSK) | ≤ 5 min | ≤ 30 min | Multi-AZ broker replication; MirrorMaker 2 cross-region |
| Redis (ElastiCache) | best-effort (cache) | ≤ 5 min | Re-warm from source of truth; replication for HA |
| Stateless services | n/a (no state) | ≤ 10 min | Redeploy from images; scale up standby region |

Platform-wide target for a regional disaster: **RTO ≤ 30 min, RPO ≤ 5 min**, driven by the slowest stateful store (PostgreSQL/Kafka). Redis is a cache — its loss costs latency (cold cache), not data.

## Data Store DR

### PostgreSQL (RDS)

The source of truth (`users` + `outbox`).

- **HA:** Multi-AZ — a standby in another AZ takes over automatically on primary failure (the writer endpoint DNS flips). pgxpool reconnects; `POSTGRES_MAX_CONN_LIFETIME` recycles stale connections.
- **Backups:** automated daily snapshots + continuous WAL archiving enabling **Point-in-Time Recovery (PITR)** to any moment within the retention window (RPO ≤ 5 min).
- **Cross-region:** a cross-region read replica (promotable) for regional DR.

**Restore (PITR):**
```bash
# Restore to a new instance at a chosen timestamp (within retention)
aws rds restore-db-instance-to-point-in-time \
  --source-db-instance-identifier users-prod \
  --target-db-instance-identifier users-prod-restored \
  --restore-time 2026-06-08T12:00:00Z
# Then repoint POSTGRES_DSN to the restored writer endpoint and roll the pods.
```
After restore, the outbox relay resumes and drains any backlog (at-least-once, no events lost — see [outbox-backlog](../runbooks/outbox-backlog.md)).

### Kafka (MSK)

The event backbone (`user.events.v1`).

- **HA:** topic replication factor ≥ 3 across AZs; broker loss is transparent to producers/consumers.
- **Cross-region:** **MirrorMaker 2** replicates the topic to the standby region; consumers there process the mirrored stream.
- **Recovery:** consumer offsets persist per group, so after a broker/region event consumers resume where they left off. Because the **outbox is the durable source** of events, even a total Kafka loss is recoverable: re-publish from `outbox` (unpublished rows replay automatically; published rows can be replayed for a full rebuild if retention is lost).

### Redis (ElastiCache)

A cache, not a source of truth.

- **HA:** replication (primary + replica) with automatic failover for availability.
- **DR:** no restore needed — on loss, the cache is **re-warmed from PostgreSQL** via cache-aside on the next reads. Expect a temporary latency bump (more DB reads) until the hot set repopulates. Optionally pre-warm hot keys on cutover.

## What Survives What

| Failure | User writes | Reads | Events | Action |
| --- | --- | --- | --- | --- |
| One pod / AZ | unaffected (multi-replica/AZ) | unaffected | unaffected | none |
| Redis down | unaffected | slower (DB fallback) | unaffected | re-warm; [high-latency](../runbooks/high-latency.md) |
| Kafka down | **succeed** (outbox absorbs) | unaffected | delayed | relay drains on recovery; [outbox-backlog](../runbooks/outbox-backlog.md) |
| Postgres primary | fail until failover | cached only | stalled | Multi-AZ failover; [database-failover](../runbooks/database-failover.md) |
| Whole region | fail until cutover | fail until cutover | mirrored | regional failover (below) |

The outbox is the key resilience asset: a Kafka outage degrades to *delayed* events, never *lost* writes.

## Multi-Region Failover Runbook

Topology is active-passive (see [diagram](../architecture/diagrams.md#disaster-recovery-topology)). Standby region runs scaled-down workloads with replicated data.

1. **Declare** the regional incident; assign an incident commander; start a timeline.
2. **Confirm** the primary region is truly lost (not a transient blip) — avoid an unnecessary failover.
3. **Promote PostgreSQL:** promote the cross-region read replica to primary in the standby region. Note the new writer endpoint.
4. **Confirm Kafka:** verify the mirrored `user.events.v1` is current in the standby (MirrorMaker lag) and that consumer groups can resume.
5. **Scale up standby workloads:** raise replica counts (HPA floors) for `gateway`, `user-service`, `notification`, `audit`; point `POSTGRES_DSN`/`KAFKA_BROKERS` at standby endpoints (via ConfigMap/Secret).
6. **Re-warm Redis:** optional pre-warm; otherwise it fills via cache-aside.
7. **Cut traffic:** flip Route 53 (health-checked failover) to the standby region's ingress.
8. **Verify:** run the [end-to-end walkthrough](../../README.md#end-to-end-walkthrough); confirm RED/SLO dashboards healthy; confirm event fan-out works.
9. **Communicate** status; record RTO/RPO actually achieved.

## Failback

After the primary region recovers:
1. Re-establish replication **from** the now-active standby **back to** the recovered region (reverse direction).
2. Let it fully catch up (zero replication lag).
3. Schedule a controlled cutover during a low-traffic window (reverse of steps 3–8 above).
4. Avoid a "split-brain" — ensure only one region accepts writes at any time during the transition.

## Game-Day Checklist

Practice DR before you need it. Run quarterly:

- [ ] Trigger an RDS Multi-AZ failover (reboot-with-failover) in staging; measure reconnect time and confirm `MAX_CONN_LIFETIME` recycles pools.
- [ ] Perform a PITR restore to a scratch instance; verify data integrity and outbox drain.
- [ ] Kill a Kafka broker; confirm producers/consumers are unaffected and lag recovers.
- [ ] Kill Redis; confirm reads fall back to Postgres and latency recovers as cache re-warms.
- [ ] Full regional failover drill in staging: promote replica, flip DNS, validate the walkthrough, measure RTO/RPO.
- [ ] Inject a poison Kafka message; confirm DLQ routing and idempotent replay.
- [ ] Verify backups exist and are restorable (a backup you've never restored is a hope, not a backup).
- [ ] Confirm runbooks ([index](../runbooks/README.md)) are current and the on-call rotation knows where they are.
- [ ] Record findings; file follow-ups; update RTO/RPO targets if reality differs.
