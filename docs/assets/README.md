# Documentation Assets

> This directory holds the images embedded in the root [README](../../README.md) and other docs.

## Shipped assets (hand-authored SVG — render on GitHub, no capture needed)

These are committed and already wired into the README. They are vector, theme-consistent, and have **zero broken-link risk**:

| Filename | Type | What it shows | Embedded in |
| --- | --- | --- | --- |
| `banner.svg` | Hero | Project title, tagline, tech-stack chips | README top |
| `architecture.svg` | Diagram | Edge → service → data → events → observability topology | README → Architecture |
| `event-flow.svg` | Diagram | Transactional outbox → relay → Kafka → consumers | README → Architecture |
| `grafana-red.svg` | Mockup | Grafana "Service Overview (RED)" dashboard | README → Screenshots |
| `jaeger-trace.svg` | Mockup | End-to-end Jaeger trace waterfall (with the async outbox boundary) | README → Screenshots |
| `loki-logs.svg` | Mockup | Loki logs correlated by `trace_id` | README → Screenshots |

The three *mockups* illustrate what each tool shows for one request. If you want **real captures** from your own running stack, follow the steps below and swap the `.svg` links in the README for your `.png` files.

| Replace with | What to capture |
| --- | --- |
| `grafana-red.png` | Grafana "Service Overview (RED)" dashboard |
| `jaeger-trace.png` | A single end-to-end Jaeger trace |
| `loki-logs.png` | Loki logs filtered by `trace_id` |

Optional (nice to have): `grafana-slo.png` for the "User Service / SLO" dashboard.

## How to capture them

First bring up the stack and generate traffic so the dashboards/traces have data:

```bash
make up
# run the end-to-end walkthrough from the README to create/get/list users a few times,
# or generate load:
k6 run test/load/users_smoke.js
```

### 1. `grafana-red.png` — Service Overview (RED)

- Open Grafana at http://localhost:3000 (admin / admin).
- Open the **"Service Overview (RED)"** dashboard.
- Set the time range to the last 15–30 minutes (so the panels are populated).
- Capture all three RED panels in one shot: **Rate** (`http_server_requests_total`), **Errors** (5xx ratio), **Duration** (p50/p95/p99 from `http_server_request_duration_seconds`).
- Bonus: also capture **"User Service / SLO"** (latency quantiles + outbox panel: `user_outbox_pending_events`, `user_outbox_events_published_total`) as `grafana-slo.png`.

### 2. `jaeger-trace.png` — end-to-end trace

- Open Jaeger at http://localhost:16686.
- Service: select `gateway` (or `user-service`), Operation: the create/get request, then **Find Traces**.
- Open one trace and expand the spans. The ideal capture shows the full span tree:
  **gateway → user-service → postgres → kafka → notification** (and/or audit), demonstrating context propagation across HTTP, DB, and Kafka.
- A **POST /api/v1/users** trace is best because it fans out into the event path.

### 3. `loki-logs.png` — logs by `trace_id`

- Copy the `trace_id` from the Jaeger trace above.
- In Grafana → **Explore** → select the **Loki** data source.
- Query by the trace id, e.g.: `{service=~".+"} | json | trace_id="<paste-trace-id>"`.
- Capture the result showing the **same `trace_id` across multiple services** (gateway, user-service, and the consumer), proving log↔trace correlation.

## Conventions

- **Format:** PNG, light or dark theme (be consistent across the three).
- **Width:** ~1200–1600px works well in the README without being huge.
- **Redaction:** these come from a local demo, so there's no real PII — but if you capture from a shared environment, redact tokens, emails, and IPs.
- Keep file sizes reasonable (compress if over ~500 KB).

These screenshots make the observability story tangible for reviewers — they are the visual proof that the [observability design](../adr/0004-observability-stack.md) actually works end to end.
