# SLI / SLO / Error-Budget / Burn-Rate methodology

## Definitions

| Term | Definition used here |
|------|----------------------|
| **SLI** (Service Level Indicator) | A quantitative measurement of service behaviour. E.g. _fraction of HTTP requests that return a non-5xx response_. |
| **SLO** (Service Level Objective) | A target value (or range) for an SLI. E.g. _99.9% of requests succeed over a rolling 30-day window_. |
| **Error budget** | The complement of the SLO: the allowed fraction of bad events. At 99.9% the budget is **0.1%** of all requests per month (~43.8 minutes of full outage equivalent). |
| **Burn rate** | How fast the error budget is consumed relative to the sustainable rate. A burn rate of 1 means the budget will be exactly exhausted at the end of the window. A burn rate of 14.4 means the monthly budget will be gone in ~50 hours. |

---

## SLIs implemented

### HTTP Availability SLI
```
good_events  = http_server_requests_total{status!~"5.."}
total_events = http_server_requests_total
SLI          = rate(good_events[window]) / rate(total_events[window])
```
5xx responses are the error class. 4xx responses are **not** counted as errors (they reflect client mistakes, not service unavailability).

### HTTP Latency SLI
```
SLI_p95 = histogram_quantile(0.95, rate(http_server_request_duration_seconds_bucket[window]))
SLI_p99 = histogram_quantile(0.99, ...)
```
Target: p95 < 200 ms, p99 < 500 ms.

### Outbox SLI
```
good   = rate(user_outbox_events_published_total[window])
errors = rate(user_outbox_publish_errors_total[window])
```

---

## Error-budget burn-rate alerts

Following the **multi-window, multi-burn-rate** approach from the Google SRE Workbook (Chapter 5).

### Why two windows per tier?

A single short window catches real incidents quickly but also fires on short spikes.
A single long window catches sustained degradation but misses acute outages.
Using **both** windows together — requiring _both_ to exceed the threshold — gives:

- **Fast detection** of real incidents (short window is sensitive).
- **Low false-positive rate** (long window must also be elevated, filtering spikes).

### Alert tiers

| Tier | Short window | Long window | Burn-rate threshold | Implied time to budget exhaustion | Severity |
|------|-------------|-------------|--------------------|---------------------------------|----------|
| Fast burn | 5 m | 1 h | > 14.4 × | ~50 hours | critical |
| Slow burn | 30 m | 6 h | > 6 × | ~5 days | warning |

### Threshold derivation

```
SLO target            = 0.999
Error budget fraction = 1 - 0.999 = 0.001

Fast burn threshold = 14.4
  → At 14.4× rate, 5-minute window consumes:
    14.4 × (5min / 43,200min) = ~0.167% of monthly budget per 5 minutes.
  → Monthly budget exhausted in: 30 days / 14.4 ≈ 50 hours.

Slow burn threshold = 6
  → Monthly budget exhausted in: 30 days / 6 = 5 days.
```

### Error-budget policy

| Budget remaining | Action |
|-----------------|--------|
| > 50% | Normal development velocity; deploy freely. |
| 25–50% | Review recent deployments; increase test coverage before next deploy. |
| 10–25% | Feature freeze; focus on reliability improvements only. |
| < 10% | Incident declared; paging on-call; all changes halted pending SRE sign-off. |
| 0% | Post-mortem required before any production changes. |

---

## Recording rules strategy

Recording rules pre-compute expensive expressions (histogram_quantile, multi-label sums) at a 30-second cadence. This ensures:

1. Dashboard queries return in milliseconds regardless of data volume.
2. Alert evaluation is deterministic — no per-alert range-query fan-out.
3. Consistent naming across dashboards and alerts eliminates expression divergence.

All recording rules follow the `<aggregation>:<metric>:<window>` naming convention from the [Prometheus recording rule best practices](https://prometheus.io/docs/practices/rules/).
