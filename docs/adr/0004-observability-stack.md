# ADR-0004: Observability Stack — OTel Traces + Prometheus Metrics + slog/Loki Logs

- **Status:** accepted
- **Date:** 2026-06-08
- **Deciders:** Platform engineering
- **Tags:** ops, observability

## Context and Problem Statement

We need the three telemetry signals — traces, metrics, logs — to be correlated, vendor-neutral, and cheap to operate. A key sub-decision: should metrics also flow through OpenTelemetry, or should we keep Prometheus's pull-based metrics pipeline separate from OTel tracing? Each signal has different cardinality, retention, and query characteristics, and conflating them can hurt both.

## Decision Drivers

- Cross-signal correlation via a single key (`trace_id`).
- Vendor neutrality (no lock-in to one APM).
- Operational maturity and cost (pull-based metrics + alerting are battle-tested).
- Low overhead in the hot path.

## Considered Options

1. **Split pipeline:** OTel for traces (OTLP → collector → Jaeger), Prometheus client for metrics (pull `:9091/metrics`), slog JSON logs → Promtail → Loki.
2. **All-OTel:** traces *and* metrics *and* logs through the OTel SDK + collector (OTLP everywhere).
3. **Vendor APM** (single SaaS agent for all three).

## Decision Outcome

Chosen option: **split pipeline**.

- **Traces:** OpenTelemetry SDK instruments HTTP (`pkg/httpx`), gRPC (`pkg/grpcx`), and Kafka (trace context injected into headers), exported via **OTLP** to the collector (`observability/otel-collector/config.yaml`) → Jaeger. Sampling via `OTEL_TRACES_SAMPLER_RATIO`.
- **Metrics:** **Prometheus** `client_golang` exposes `/metrics` on the admin port `:9091`; Prometheus scrapes it (`observability/prometheus/prometheus.yml`). Recording rules and SLO burn-rate rules live in `observability/prometheus/rules/`.
- **Logs:** `slog` JSON via `pkg/log`, enriched with `trace_id`/`span_id`, shipped by Promtail → Loki.
- **Correlation:** Grafana ties all three together by `trace_id`.

Key metrics: `http_server_requests_total{method,route,status}`, `http_server_request_duration_seconds` (histogram), `grpc_server_handled_total{method,code}`, `user_outbox_{events_published_total,publish_errors_total,pending_events}`.

### Consequences

**Positive**
- Each signal uses the tool best suited to it: Prometheus's mature pull model + PromQL + alerting for metrics; OTel's propagation for traces; Loki's cheap log storage.
- Vendor-neutral: Jaeger/Prometheus/Grafana/Loki are all OSS and swappable; the collector decouples export.
- Correlated debugging: from a Grafana RED panel → trace in Jaeger → logs in Loki, all by `trace_id`.

**Negative / Trade-offs**
- Two telemetry pipelines to run/configure instead of one.
- Metric instrumentation is Prometheus-specific rather than OTel-portable.

**Neutral / Follow-ups**
- The OTel collector can later receive OTel metrics too if we want to unify; the split is a starting choice, not a wall.
- SLOs: 99.9% availability, reads p95<200ms / p99<500ms, with multi-window burn-rate alerts (see [runbooks](../runbooks/README.md)).

## Pros and Cons of the Options

### Split (OTel traces + Prometheus metrics + Loki logs)
- Good: best tool per signal, mature alerting, vendor-neutral.
- Bad: two pipelines.

### All-OTel
- Good: one SDK, one wire format, future-facing.
- Bad: OTel metrics + collector-as-scrape-target is less battle-tested than Prometheus's pull model for alerting; risks pushing high-cardinality data through one path.

### Vendor APM
- Good: turnkey, one agent.
- Bad: lock-in, cost at scale, opaque sampling — contrary to the portability NFR.

## Links

- Rules: `observability/prometheus/rules/recording.yml`.
- Collector: `observability/otel-collector/config.yaml`.
- Tracing across services: [distributed-systems.md → Distributed Tracing](../system-design/distributed-systems.md#distributed-tracing).
- Operational response: [runbooks](../runbooks/README.md).
