# Runbook: Kafka Consumer Lag

**Alert:** consumer-group lag (e.g. `KafkaConsumerLagHigh`) · **Severity:** Sev2 · [Runbook index](README.md)

## Alert / Symptom

A consumer group (`notification` or `audit`) lag on `user.events.v1` is high and rising — consumers are not keeping up with produced events. The committed offset trails the log end offset by a growing margin.

## Impact

Downstream effects are delayed: `notification` sends welcome/lifecycle messages late; `audit` records compliance events late. No write-path impact (producers are decoupled). Each consumer group is independent — one lagging group does not slow the other (bulkhead via separate groups).

## Dashboards & Queries

- Grafana: consumer-lag panel (per group/partition).
- Lag (via a Kafka lag exporter or `kafka-consumer-groups`):
  ```bash
  kafka-consumer-groups.sh --bootstrap-server $KAFKA_BROKERS \
    --describe --group notification   # repeat for audit
  ```
- Consumer processing health: the service's own logs (errors per message, dedupe hits) and its admin `/readyz`.

## Diagnosis

1. **Which group, which partitions?** Lag concentrated on a few partitions suggests a hot key (a very active user id) or a stuck partition; uniform lag suggests under-provisioned consumers or slow processing.
2. **Are consumers running and healthy?** Check pod status and `/readyz`. A crash-looping consumer commits no offsets → lag climbs.
3. **Slow processing?** Inspect per-message latency in logs/traces (the trace continues from the producer via injected context). A slow downstream (email provider for `notification`, datastore for `audit`) backs up consumption.
4. **Poison message?** Repeated errors on the same offset = a message the consumer can't process. Look for a stuck offset and error logs referencing a specific `ce-id`.
5. **Rebalancing thrash?** Frequent group rebalances (scaling churn, long processing > `max.poll.interval`) stall progress.

## Mitigation / Remediation

- **Under-provisioned** → add consumer replicas, **up to the partition count** (parallelism is capped by partitions). If already at the cap, **increase partitions** on `user.events.v1`, then scale consumers. See [scaling guide](../guides/scaling.md#kafka).
- **Slow downstream** → mitigate the dependency (e.g. email provider throttling); consider batching or async hand-off so consumption isn't blocked.
- **Poison message** → route it to the **dead-letter** destination so the partition unblocks; capture the `ce-id` for replay. Because consumption is idempotent (dedupe by id), DLQ replay is safe.
- **Rebalance thrash** → reduce processing time per poll / raise `max.poll.interval.ms`; stabilize replica count.
- **Backlog after fix** → consumers catch up automatically (at-least-once); verify lag trends to zero.

## Rollback

If a consumer deploy introduced the slowdown/poison handling regression, roll back the affected consumer ([deploy-rollback](deploy-rollback.md)). Offsets persist in the group, so it resumes where it left off.

## Escalation

- Lag rising > **30 min** or DLQ filling → escalate to the owning service team and the Kafka owner.
- Suspected duplicate side effects (e.g. duplicate emails) → check the consumer's idempotency/dedupe path; this indicates a dedupe bug, not normal at-least-once behavior.
