# Runbook: Outbox Backlog Growing

**Alert:** `OutboxBacklogGrowing` · **Severity:** Sev2 · [Runbook index](README.md)

## Alert / Symptom

`user_outbox_pending_events` is rising and not draining — unpublished rows are accumulating in the `outbox` table faster than the relay publishes them. Often accompanied by a rising `user_outbox_publish_errors_total`.

## Impact

User writes still succeed (the outbox decouples writes from publishing), so there's **no immediate write-path impact**. But domain events are delayed: `notification` (welcome emails) and `audit` (compliance log) fall behind reality. Sustained backlog risks SLA on event delivery and grows the table.

## Dashboards & Queries

- Grafana: "User Service / SLO" → Outbox panel.
- Key metrics / recording rules:
  ```promql
  user_outbox_pending_events
  job:outbox_publish_rate:rate5m     # rate(user_outbox_events_published_total[5m])
  job:outbox_error_rate:rate5m       # rate(user_outbox_publish_errors_total[5m])
  job:outbox_error_ratio:rate5m
  ```
- Direct DB check:
  ```sql
  SELECT count(*) AS pending FROM outbox WHERE published_at IS NULL;
  SELECT min(created_at) AS oldest_unpublished FROM outbox WHERE published_at IS NULL;
  ```

## Diagnosis

1. **Publishing or polling?**
   - `publish_rate ≈ 0` **and** `error_rate > 0` → the relay is reaching Kafka but failing to publish (broker down, topic missing, auth/ACL, message too large). Check `user-service` logs (publish errors include the broker error).
   - `publish_rate ≈ 0` **and** `error_rate ≈ 0` → the relay isn't running or isn't polling (crashed goroutine, DB unreachable for the relay's `SELECT ... FOR UPDATE SKIP LOCKED`, or `OUTBOX_POLL_INTERVAL` misconfigured).
   - `publish_rate > 0` but **slower than write rate** → throughput shortfall: poll interval too long, `OUTBOX_BATCH_SIZE` too small, or a write spike.
2. **Kafka health:** is the broker up and the `user.events.v1` topic present/writable? Check MSK / `make logs` for the kafka container locally.
3. **DB health:** the relay needs the primary; a degraded DB starves the relay (see [database-failover](database-failover.md)).

## Mitigation / Remediation

- **Kafka unavailable/misconfigured** → restore the broker / create the topic / fix ACLs. The relay retries automatically (rows stay `published_at IS NULL`), so the backlog drains once publishing recovers — at-least-once, no events lost.
- **Throughput shortfall** → increase `OUTBOX_BATCH_SIZE`, shorten `OUTBOX_POLL_INTERVAL`, and/or scale user-service replicas (the `FOR UPDATE SKIP LOCKED` poll is safe for concurrent relays). See [scaling guide](../guides/scaling.md).
- **Relay not running** → check for a crashed pod / panic in logs; `kubectl rollout restart deployment/user-service`.
- **Oversized payloads** → if publishes fail on message size, fix the producer/broker `max.message.bytes`.
- **Table bloat after recovery** → prune old published rows: `DELETE FROM outbox WHERE published_at < now() - interval '7 days';` (and vacuum). Keep a retention policy.

## Rollback

If a recent deploy changed the relay/poller behavior, roll back user-service ([deploy-rollback](deploy-rollback.md)); the backlog drains on the prior known-good version.

## Escalation

- Backlog growing > **30 min** with publishing stuck → escalate to platform on-call; engage the Kafka owner.
- If `notification`/`audit` SLAs (e.g. welcome email timeliness) are breached → notify the owning teams.
- Suspected event loss (rows disappearing without `published_at`) → Sev1, page immediately; this should not happen by design.
