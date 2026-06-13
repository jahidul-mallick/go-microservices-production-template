# On-Call Runbooks

> Operational playbooks for responding to alerts and incidents. Each runbook follows the same structure: **Alert/Symptom → Impact → Dashboards & Queries → Diagnosis → Mitigation/Remediation → Rollback → Escalation**. Alert names match the Prometheus rules shipped in `observability/prometheus/`.

## Index

| Runbook | Triggering alert(s) | When to reach for it |
| --- | --- | --- |
| [Service Down](service-down.md) | `TargetDown` | A service has no healthy targets / probes failing |
| [High Error Rate](high-error-rate.md) | `HighErrorRate` | 5xx ratio above SLO burn threshold |
| [High Latency](high-latency.md) | `HighLatencyP99` | p99 latency exceeds SLO |
| [Outbox Backlog](outbox-backlog.md) | `OutboxBacklogGrowing` | `user_outbox_pending_events` climbing |
| [Kafka Consumer Lag](kafka-consumer-lag.md) | consumer-group lag alert | `notification`/`audit` falling behind |
| [Database Failover](database-failover.md) | RDS failover / `TargetDown` cascade | PostgreSQL primary unhealthy |
| [Deploy Rollback](deploy-rollback.md) | post-deploy regression | A release made things worse |
| [Runaway Cost](runaway-cost.md) | cost/budget anomaly | Spend spiking unexpectedly |

## Conventions

- **Dashboards:** Grafana at `:3000` (local) — "Service Overview (RED)" and "User Service / SLO".
- **Traces:** Jaeger at `:16686`. **Logs:** Loki via Grafana Explore, filter by `trace_id`.
- **Metrics:** Prometheus at `:9090`; recording rules pre-compute SLIs (`job:http_*`, `job:outbox_*`).
- **Severity:** Sev1 = customer-facing outage / data loss risk; Sev2 = degraded SLO; Sev3 = no user impact yet.
- **First response for any Sev1/Sev2:** declare the incident, post in the incident channel, and start a timeline before deep diagnosis.

## Golden signals & SLOs

- Availability SLO **99.9%**; reads **p95 < 200 ms / p99 < 500 ms**.
- RED: `http_server_requests_total{method,route,status}`, `http_server_request_duration_seconds`.
- Outbox health: `user_outbox_{events_published_total,publish_errors_total,pending_events}`.
- gRPC: `grpc_server_handled_total{method,code}`.

See [ADR-0004](../adr/0004-observability-stack.md) for the observability design and [HLD §3](../system-design/hld.md#3-non-functional-requirements) for the targets.
