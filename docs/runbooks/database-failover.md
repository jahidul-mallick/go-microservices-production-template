# Runbook: Database Failover (PostgreSQL)

**Alert:** RDS event / `TargetDown` cascade / connection errors · **Severity:** Sev1 · [Runbook index](README.md)

## Alert / Symptom

The PostgreSQL primary is unhealthy or unreachable: connection errors in user-service logs, readiness failing (`/readyz` reports DB down), `HighErrorRate`/`TargetDown` firing, or an RDS Multi-AZ failover event. Writes and uncached reads fail.

## Impact

**Sev1.** The user-service cannot read uncached data or write. Writes fail (so no new outbox events), and the outbox relay stalls (it needs the primary). Cached reads may still succeed from Redis until TTL expiry. The whole public API degrades.

## Dashboards & Queries

- Grafana: "Service Overview (RED)" (errors/latency spike), DB connection panels.
- Prometheus:
  ```promql
  up{job="user-service"} == 0
  rate(http_server_requests_total{status=~"5..",job="user-service"}[5m])
  ```
- DB-side: RDS console events, `pg_stat_activity`, replication lag (`pg_stat_replication`), connection count vs `max_connections`.
- App logs (Loki): connection-refused / pool-timeout errors with `trace_id`.

## Diagnosis

1. **Failover in progress or required?**
   - **Multi-AZ:** RDS promotes the standby automatically; the writer endpoint DNS flips. Expect a short window (typically ~60–120s) of connection errors while DNS/connections re-establish.
   - **Manual:** if the primary is wedged but no auto-failover triggered, initiate failover (reboot-with-failover) from the RDS console / Terraform-managed parameter.
2. **Connection exhaustion vs. instance failure?** If `max_connections` is saturated (too many pods × `POSTGRES_MAX_CONNS`), the instance is alive but rejecting connections — this is a pooling problem, not a failover (see PgBouncer in [scaling guide](../guides/scaling.md)).
3. **Replica lag:** if reads were routed to a replica, confirm the replica isn't stale/promoted unexpectedly.

## Mitigation / Remediation

- **Let Multi-AZ failover complete.** The pgxpool reconnects automatically; `POSTGRES_MAX_CONN_LIFETIME` caps stale connections so the pool recycles onto the new writer. If connections remain pinned to the old endpoint, `kubectl rollout restart deployment/user-service` to force fresh pools.
- **Connection exhaustion** → reduce per-pod `POSTGRES_MAX_CONNS` or replica count, or front RDS with **PgBouncer** (transaction pooling) so 20×N pods don't each hold 20 server connections.
- **Primary lost, no standby** → restore from automated backup / PITR (RPO ≤ 5 min); see [disaster-recovery guide](../guides/disaster-recovery.md) for the procedure and RTO/RPO.
- **After recovery:** the outbox relay resumes and drains any backlog (at-least-once, no events lost). Verify `user_outbox_pending_events` returns to baseline ([outbox-backlog](outbox-backlog.md)).

## Rollback

Not a deploy-rollback scenario unless a recent migration caused it. If a bad migration is implicated: `make migrate-down` (or `server migrate down`) to roll back the last migration, after confirming it's safe. Otherwise restore-from-backup is the recovery path, not rollback.

## Escalation

- Page the **database owner immediately** for any Sev1 DB failure.
- Failover/restore not complete within RTO (**30 min**) → escalate to incident commander; consider read-only/degraded mode (serve cached reads, queue/deny writes).
- Data loss suspected (PITR needed) → involve data owner and follow DR guide; preserve snapshots before any destructive action.
