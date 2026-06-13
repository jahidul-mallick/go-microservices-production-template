# Observability stack

This directory contains the complete observability configuration for the platform. Everything is wired into `deploy/docker/docker-compose.yml` and works out of the box with `make up`.

---

## Stack components

| Component | Image | Purpose |
|-----------|-------|---------|
| **OpenTelemetry Collector** | `otel/opentelemetry-collector-contrib:0.116.0` | Receive, process, and route traces |
| **Jaeger** | `jaegertracing/all-in-one:1.62.0` | Distributed trace storage and UI |
| **Prometheus** | `prom/prometheus:v3.1.0` | Metrics scraping, storage, alerting |
| **Loki** | `grafana/loki:3.3.2` | Log aggregation and querying |
| **Promtail** | `grafana/promtail:3.3.2` | Log collection from Docker containers |
| **Grafana** | `grafana/grafana:11.4.0` | Unified dashboards across all signals |

---

## Data flow

```
┌──────────────────────────────────────────────────────────┐
│                  Application Services                    │
│   user · gateway · notification · audit                  │
│                                                          │
│   OTLP/gRPC  ──────────────────────►  otel-collector    │
│   :4317                                    │             │
│                                            │ OTLP/gRPC   │
│   /metrics (admin :9091)  ──►  Prometheus  │             │
│                                            ▼             │
│   stdout (JSON/slog)  ──►  promtail   Jaeger:4317       │
│                                 │                        │
└─────────────────────────────────┼────────────────────────┘
                                  │
                  ┌───────────────┼───────────────┐
                  ▼               ▼               ▼
               Loki:3100    Prometheus:9090   Jaeger:16686
                  │               │               │
                  └───────────────┴───────────────┘
                                  │
                            Grafana:3000
                    (traces ↔ logs ↔ metrics correlated
                     via trace_id / exemplars)
```

### Trace path
1. Each service SDK exports spans to `otel-collector:4317` (OTLP/gRPC).
2. The collector enriches with `deployment.environment` and batches.
3. Spans are forwarded to `jaeger:4317` (OTLP/gRPC).
4. Jaeger stores and serves the trace UI at `http://localhost:16686`.

### Metrics path
1. Each service exposes Prometheus metrics on its **admin port 9091** at `/metrics`.
2. Prometheus scrapes every 15 s.
3. Recording rules pre-compute SLI aggregations (rates, ratios, quantiles).
4. Alerting rules fire on SLO burn-rate conditions.

### Log path
1. Services write JSON (slog) to stdout.
2. Promtail discovers containers via `/var/run/docker.sock`, parses the JSON, and extracts low-cardinality labels (`service`, `level`, `env`).
3. `trace_id` is stored as Loki structured metadata (not a label), so it is filterable without cardinality cost.
4. Logs are pushed to `http://loki:3100/loki/api/v1/push`.

### Cross-signal correlation
- **Trace → Logs**: Jaeger UI links to Loki via `trace_id` (configured in `datasources.yml` under `tracesToLogsV2`).
- **Logs → Trace**: Loki `derivedFields` extract `trace_id` from the JSON body and render a "View in Jaeger" link.
- **Metrics → Trace**: Prometheus exemplars carry `trace_id`; Grafana wires these to Jaeger via `exemplarTraceIdDestinations`.

---

## Local access

| UI | URL | Credentials |
|----|-----|-------------|
| Grafana | http://localhost:3000 | admin / admin |
| Prometheus | http://localhost:9090 | — |
| Jaeger UI | http://localhost:16686 | — |
| Loki (API) | http://localhost:3100 | — |
| OTel Collector health | http://localhost:13133 | — |

---

## Dashboards

| File | UID | Description |
|------|-----|-------------|
| `grafana/dashboards/service-overview.json` | `service-overview` | RED method for any service (templated `$service` variable) |
| `grafana/dashboards/user-service-slo.json` | `user-service-slo` | User-service SLO gauge, error-budget, burn rate, outbox, gRPC RED |

---

## Alerting rules

| File | Content |
|------|---------|
| `prometheus/rules/recording.yml` | SLI recording rules (rates, ratios, quantiles, burn-rate windows) |
| `prometheus/rules/alerts.yml` | TargetDown, HighErrorRate, HighLatency, SLO burn-rate (fast+slow), Outbox, K8s |
| `prometheus/rules/README.md` | Methodology: SLI/SLO/error-budget/burn-rate explained |

---

## SLO definitions

See `slo/slo.yaml` for Sloth-compatible SLO specs and `slo/README.md` for usage.

---

## Kubernetes deployment notes

For production K8s deployments, the recommended path is:

1. **kube-prometheus-stack** helm chart installs Prometheus Operator, Grafana, Alertmanager, and pre-built dashboards.
2. Add a `ServiceMonitor` per service (template in `prometheus/prometheus.yml` comments).
3. Replace Promtail with the **Loki stack** helm chart or the **Grafana Agent** (now Alloy) which supports pod log discovery natively.
4. Replace the collector's `inmemory` ring with `etcd` or `memberlist` if running multiple collector replicas.
5. Use Loki's **object storage** backend (S3/GCS) instead of the filesystem backend.
6. Run `sloth generate -i observability/slo/slo.yaml` in CI and commit the generated PrometheusRule CRDs.
