# Runbook: High Latency

**Alert:** `HighLatencyP99` · **Severity:** Sev2 · [Runbook index](README.md)

## Alert / Symptom

Request latency exceeds the SLO: reads p95 ≥ 200 ms or p99 ≥ 500 ms (sustained). Requests succeed but are slow; clients may time out downstream.

## Impact

Degraded user experience; downstream callers may breach their own SLOs or trip retries/circuit breakers, amplifying load. Sustained latency erodes the latency SLO and can precede an error-rate incident.

## Dashboards & Queries

- Grafana: "Service Overview (RED)" → Duration panel; "User Service / SLO" → latency quantiles.
- Recording rules:
  ```promql
  job:http_latency_p99:rate5m
  job:http_latency_p95:rate5m
  job:http_latency_p50:rate5m
  ```
- Per-route latency:
  ```promql
  histogram_quantile(0.99,
    sum by (le, route) (rate(http_server_request_duration_seconds_bucket{job="user-service"}[5m])))
  ```

## Diagnosis

1. **Where:** edge (gateway) or service (user-service)? Compare p99 across services. A wide p50→p99 gap = tail latency (GC, contention, a slow dependency), a uniform shift = systemic (saturation).
2. **Which route:** the per-route query isolates the slow endpoint (e.g. `List` doing a heavy scan vs `Get` cache miss).
3. **Trace the tail:** in Jaeger, sort by duration and inspect the slowest spans. The span breakdown tells you the culprit hop:
   - **Redis cache miss rate up** → more requests hitting Postgres; check cache hit ratio and TTL.
   - **DB span slow** → slow query, missing index, lock contention, or connection-pool wait (requests queue for a free conn when `POSTGRES_MAX_CONNS` is saturated).
   - **Kafka/publish in path** → publishing is async via the relay, so it should *not* be in the request path; if it is, investigate.
4. **Saturation:** check CPU throttling (`container_cpu_cfs_throttled_seconds_total`), pod count vs HPA target, and DB CPU.

## Mitigation / Remediation

- **Cache-miss-driven** → verify Redis health; consider raising `CACHE_TTL`; pre-warm hot keys. See [scaling guide](../guides/scaling.md#caching).
- **DB-bound** → identify the slow query (`pg_stat_statements`), add/verify indexes; route reads to a replica; increase pool only if the RDS ceiling allows (else add PgBouncer).
- **CPU-saturated** → scale out (HPA or bump replicas); check for a hot loop in a recent deploy.
- **Tail/GC** → check memory pressure and allocation rate; raise limits if throttled.
- **Edge amplification** → if Istio retries are multiplying load, confirm retries are bounded and only on idempotent calls.

## Rollback

If latency regressed after a deploy: `kubectl rollout undo deployment/<svc> -n platform` and confirm `job:http_latency_p99:rate5m` returns under SLO.

## Escalation

- p99 SLO breached > **30 min** without a clear path → escalate to platform on-call lead (Sev2 → consider Sev1 if it tips into errors/timeouts).
- DB-rooted and not improving → page database owner; see [database-failover](database-failover.md) if the primary is unhealthy.
