# Runbook: High Error Rate

**Alert:** `HighErrorRate` · **Severity:** Sev1/Sev2 (by burn rate) · [Runbook index](README.md)

## Alert / Symptom

The 5xx error ratio has crossed the SLO burn-rate threshold (multi-window: a fast burn over ~5m–1h, or a slow burn over ~6h). Clients see failed requests; the error-budget is being consumed faster than allowed.

## Impact

Requests are failing for real users. A fast burn can exhaust the monthly error budget in hours. The blast radius depends on which route(s) and service(s) are erroring.

## Dashboards & Queries

- Grafana: "Service Overview (RED)" → Errors panel; "User Service / SLO" → burn-rate panels.
- Pre-computed SLIs (recording rules):
  ```promql
  job:http_error_ratio:rate5m
  job:http_error_ratio:rate30m
  job:http_error_ratio:rate1h
  ```
- Error breakdown by route/status:
  ```promql
  sum by (route, status) (rate(http_server_requests_total{status=~"5..",job="user-service"}[5m]))
  ```
- gRPC errors: `sum by (code) (rate(grpc_server_handled_total{code!="OK"}[5m]))`

## Diagnosis

1. **Localize:** which service, which route, which status (500 vs 503)? Use the breakdown query.
2. **Correlate with change:** did errors start at a deploy, config change, or traffic spike? Overlay the deploy annotation.
3. **Trace it:** in Jaeger, find a failing trace for the route; the error span identifies the failing hop (DB, cache, downstream, panic).
4. **Read logs:** in Loki, filter by `trace_id` from the failing trace; the structured error carries the transport-agnostic error code (`pkg/errors`).
5. **Common causes:**
   - 503/timeout → a dependency is slow/down (Postgres pool exhausted, Kafka publish failing, Redis down).
   - 500 → unhandled error / panic (recovery middleware logs it), bad input not validated, or a recently shipped bug.
   - Spike correlated with traffic → rate-limit rejections (429, not 5xx) or capacity saturation.

## Mitigation / Remediation

- **Caused by a deploy** → roll back ([deploy-rollback](deploy-rollback.md)).
- **Dependency failure:**
  - Postgres → [database-failover](database-failover.md); check pool saturation (`POSTGRES_MAX_CONNS`).
  - Kafka publish errors → check `user_outbox_publish_errors_total`; see [outbox-backlog](outbox-backlog.md). Writes still succeed (outbox), so this is Sev2 unless reads also fail.
  - Redis down → reads fall through to Postgres (higher latency, not errors) unless the DB is also saturated.
- **Code bug** → roll back; hotfix forward only with a tested patch.
- **Capacity** → scale replicas (HPA or manual) if saturation-driven; raise pool sizes if DB-connection-bound (mind the RDS ceiling — see [scaling guide](../guides/scaling.md)).

## Rollback

`kubectl rollout undo deployment/<svc> -n platform`. Confirm `job:http_error_ratio:rate5m` returns below threshold and the burn-rate alert clears.

## Escalation

- Fast-burn alert + public impact → Sev1; escalate within **10 min** if not mitigated.
- Suspected data corruption (not just failures) → page database owner immediately; do **not** auto-retry writes.
- Cross-service errors with no single owner → escalate to platform on-call lead.
