![go-microservices-production-template](docs/assets/banner.svg)

# go-microservices-production-template

> A production-grade, reference Go microservices platform — hexagonal architecture, transactional outbox eventing, full OpenTelemetry observability, JWT/RBAC security, and an opinionated path from `docker compose up` to a multi-region EKS deployment.

[![Go](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/jahidul-mallick/go-microservices-production-template/ci.yml?branch=main&label=CI&logo=github)](.github/workflows/ci.yml)
[![Coverage](https://img.shields.io/badge/coverage-tracked-brightgreen.svg)](#running-tests)
[![Built with OpenTelemetry](https://img.shields.io/badge/built%20with-OpenTelemetry-425CC7?logo=opentelemetry&logoColor=white)](https://opentelemetry.io/)
[![Architecture: Hexagonal](https://img.shields.io/badge/architecture-hexagonal%20%2F%20DDD-blueviolet.svg)](docs/adr/0001-hexagonal-architecture.md)

---

## Table of Contents

- [Overview](#overview)
- [What This Demonstrates](#what-this-demonstrates)
- [Architecture](#architecture)
- [Features](#features)
- [Tech Stack](#tech-stack)
- [Repository Structure](#repository-structure)
- [Quickstart](#quickstart)
- [Running Tests](#running-tests)
- [Deployment](#deployment)
- [System Design](#system-design)
- [Scalability](#scalability)
- [Security](#security)
- [Observability](#observability)
- [Testing Strategy](#testing-strategy)
- [Screenshots](#screenshots)
- [Roadmap](#roadmap)
- [License & Author](#license--author)

---

## Overview

This repository is a **template and reference implementation** for building distributed systems in Go. It is not a toy: every cross-cutting concern that production microservices must solve — configuration, structured logging, tracing, metrics, health, graceful shutdown, authn/authz, reliable messaging, schema migration, deployment, and on-call operations — is implemented once in shared platform libraries (`pkg/`) and exercised end-to-end by a fully built **user-service** that the other services orbit.

The platform consists of four services:

| Service | Role | Listens on |
| --- | --- | --- |
| **gateway** | Edge reverse-proxy, JWT validation, rate limiting, dev token minting | `:8000` |
| **user** | Reference service: full hexagonal/DDD CRUD with outbox eventing | REST `:8080`, gRPC `:9090`, admin `:9091` |
| **notification** | Kafka consumer of `user.events.v1` (fan-out via its own consumer group) | admin only |
| **audit** | Kafka consumer of `user.events.v1` (independent consumer group) | admin only |

The user-service writes its state **and** its domain events in a single PostgreSQL transaction (the **transactional outbox** pattern). A relay then ships those events to Kafka at-least-once; `notification` and `audit` consume them independently, idempotently, and within the same distributed trace.

## What This Demonstrates

This is intended to read as the work of a staff/principal engineer. It demonstrates breadth and depth across:

- **Clean architecture at scale** — strict hexagonal/DDD boundaries in the reference service, with a domain that imports *zero* infrastructure. See [ADR-0001](docs/adr/0001-hexagonal-architecture.md).
- **Reliable distributed messaging** — no dual-write inconsistency, exactly the transactional outbox + relay pattern used in high-throughput systems. See [ADR-0003](docs/adr/0003-transactional-outbox.md).
- **Production observability** — traces, metrics, and logs correlated by `trace_id`, with RED dashboards and multi-window burn-rate SLO alerts. See [Observability](#observability).
- **Operability** — eight on-call [runbooks](docs/runbooks/README.md) whose alert names match the shipped Prometheus rules, plus DR and scaling playbooks.
- **Security engineering** — JWT/RBAC, mTLS via Istio, default-deny network policy, distroless non-root images, supply-chain scanning, and an [OWASP](docs/security/owasp-top10.md) + [STRIDE](docs/security/threat-model.md) treatment.
- **Decision discipline** — eight [MADR ADRs](docs/adr/) capturing the *why* behind every load-bearing choice.

## Architecture

The platform follows a layered edge → service → datastore → event-backbone topology. Synchronous request traffic flows through the gateway; asynchronous state-change events flow through Kafka.

![Platform architecture topology](docs/assets/architecture.svg)

The C4 models below are the machine-rendered (Mermaid) source of truth; the diagram above is the designed overview.

### C4 — System Context

```mermaid
C4Context
    title System Context — go-microservices-production-template

    Person(client, "API Client", "Web/mobile app or external service")
    Person(operator, "Operator / SRE", "Runs and observes the platform")

    System_Boundary(platform, "Platform") {
        System(api, "Microservices Platform", "Gateway + user/notification/audit services")
    }

    System_Ext(idp, "Identity Provider", "OIDC issuer (prod). Dev token minted by gateway.")
    System_Ext(obs, "Observability Backends", "Jaeger, Prometheus, Loki, Grafana")

    Rel(client, api, "REST/JSON over HTTPS", "JWT bearer")
    Rel(operator, obs, "Dashboards, traces, logs, alerts")
    Rel(api, idp, "Validates JWT / discovers JWKS", "OIDC")
    Rel(api, obs, "OTLP traces, /metrics scrape, JSON logs")
```

### C4 — Container

```mermaid
C4Container
    title Container Diagram — Platform Internals

    Person(client, "API Client")

    System_Boundary(c, "Platform") {
        Container(gw, "gateway", "Go / chi", "Edge: routing, JWT validation, rate limit, dev /auth/token")
        Container(user, "user-service", "Go / hexagonal", "REST :8080, gRPC :9090, admin :9091")
        Container(notif, "notification", "Go / Kafka consumer", "Reacts to user events")
        Container(audit, "audit", "Go / Kafka consumer", "Immutable audit log of user events")

        ContainerDb(pg, "PostgreSQL", "RDBMS", "users + outbox tables (one tx)")
        ContainerDb(redis, "Redis", "Cache", "Cache-aside reads")
        ContainerQueue(kafka, "Kafka", "Event backbone", "topic user.events.v1")
    }

    Rel(client, gw, "HTTPS + JWT")
    Rel(gw, user, "REST / gRPC")
    Rel(user, pg, "pgx: write entity + outbox in 1 tx")
    Rel(user, redis, "Cache-aside (no password hash)")
    Rel(user, kafka, "Relay publishes outbox → Kafka", "FOR UPDATE SKIP LOCKED")
    Rel(kafka, notif, "Consumer group: notification")
    Rel(kafka, audit, "Consumer group: audit")
```

### Event flow — transactional outbox

The signature reliability pattern: state and its domain event are written in **one** PostgreSQL transaction, then a relay ships the event to Kafka at-least-once for idempotent consumers.

![Transactional outbox event flow](docs/assets/event-flow.svg)

Component (hexagon), deployment, mesh, request-lifecycle, event-flow, and DR diagrams live in **[docs/architecture/diagrams.md](docs/architecture/diagrams.md)**.

## Features

**API**
- REST (chi) public surface: versioned `/api/v1/users` with Create/Get/List/Update/Delete.
- gRPC inter-service API (`platform.user.v1.UserService`), buf v2 workspace, generated Go in `api/gen/go`.
- RFC-7807-style structured error responses via a transport-agnostic error package.
- Keyset (cursor) pagination on list endpoints.

**Data**
- PostgreSQL via `pgxpool` with tuned pool sizing and connection lifetime.
- Embedded SQL migrations with a built-in runner (`server migrate up|down`, `AUTO_MIGRATE`).
- Cache-aside reads through Redis (password hash deliberately omitted from cached projection).

**Eventing**
- Transactional outbox: entity + event written in a single transaction.
- Relay using `FOR UPDATE SKIP LOCKED` for safe concurrent polling and at-least-once delivery.
- CloudEvents v1.0 JSON envelope; events keyed by user id for per-user ordering.
- Fan-out to independent consumer groups (`notification`, `audit`) with idempotent, dedupe-by-id consumption.

**Resilience**
- Signal-based graceful shutdown supervisor (`pkg/run`).
- Edge + per-pod rate limiting (token bucket).
- Istio outlier-detection circuit breaking and retries; bulkhead isolation via pools and partitions.
- At-least-once delivery + idempotent consumers + dead-letter handling.

**Observability**
- OpenTelemetry tracing exported via OTLP to a collector → Jaeger.
- Prometheus metrics on `:9091/metrics`; RED method-level histograms and counters.
- Structured JSON logs with `trace_id`/`span_id` correlation → Promtail → Loki → Grafana.
- Recording rules + multi-window burn-rate SLO alerts.

**Security**
- JWT auth (HS256 today, RS256/OIDC-ready) with RBAC permissions (`users:read`, `users:write`).
- mTLS (Istio `STRICT`), default-deny `NetworkPolicy`, distroless non-root images.
- SBOM (CycloneDX/syft), image signing (cosign), Trivy + govulncheck in CI.

**Delivery**
- Multi-stage distroless Docker builds; Helm chart + Kustomize overlays (dev/staging/prod).
- Istio traffic management (canary / blue-green, circuit breaking).
- Terraform AWS/EKS modules (vpc, eks, rds, elasticache, msk, iam/IRSA, monitoring).
- GitHub Actions (`ci`, `release`, `security`) + Jenkins pipeline.

## Tech Stack

| Category | Technology | Why |
| --- | --- | --- |
| Language | Go 1.25 | Static binaries, great concurrency, fast builds, strong stdlib for services |
| HTTP router | go-chi/chi v5 | Idiomatic, middleware-first, `net/http`-native (no framework lock-in) |
| RPC | gRPC + Protobuf (buf v2) | Strongly-typed, efficient internal contracts with codegen + linting |
| Database | PostgreSQL + pgx/pgxpool | ACID transactions enable the outbox; pgx is the fastest Go driver |
| Cache | Redis (go-redis v9) | Low-latency cache-aside for read scaling |
| Event bus | Apache Kafka (franz-go) | Durable, partitioned, replayable log; ordering + consumer groups |
| Auth | golang-jwt v5 + custom RBAC | Stateless edge auth; OIDC-ready upgrade path |
| Tracing | OpenTelemetry SDK + OTLP | Vendor-neutral distributed tracing across HTTP/gRPC/Kafka |
| Metrics | Prometheus client_golang | Pull-based, label-rich RED/USE metrics, mature alerting |
| Logs | slog (JSON) + Loki/Promtail | Structured logs correlated to traces by `trace_id` |
| Containers | Docker multi-stage, distroless | Tiny, non-root, low-CVE images |
| Orchestration | Kubernetes + Helm + Kustomize | Declarative deploys with per-env overlays |
| Service mesh | Istio | mTLS, traffic shifting, circuit breaking, authz |
| IaC | Terraform (AWS/EKS) | Reproducible, reviewable cloud infrastructure |
| CI/CD | GitHub Actions + Jenkins | Test, scan, sign, release |

## Repository Structure

```
.
├── api/                      # Protobuf contracts (buf v2 workspace) → generated Go
│   ├── proto/platform/       #   platform.common.v1, platform.user.v1
│   └── gen/go/               #   generated Go stubs
├── pkg/                      # Shared platform libraries (the "framework")
│   ├── config/               #   12-factor env config loader
│   ├── log/                  #   slog + trace correlation
│   ├── telemetry/            #   OTel tracing + Prometheus metrics
│   ├── errors/               #   transport-agnostic error codes
│   ├── httpx/                #   HTTP middleware, server, admin mux
│   ├── grpcx/                #   gRPC interceptors, error mapping, server
│   ├── auth/                 #   JWT verify/issue + RBAC
│   ├── health/              #   liveness / readiness / startup probes
│   ├── postgres/             #   pgxpool + embedded migration runner
│   ├── redis/  kafka/        #   datastore + franz-go clients
│   ├── run/                  #   signal-based graceful shutdown supervisor
│   └── version/              #   build metadata
├── services/
│   ├── user/                 # Reference service (hexagonal/DDD)
│   │   ├── internal/domain/  #   aggregate, value objects, events, ports
│   │   ├── internal/app/     #   use cases (cache-aside, stages events)
│   │   ├── internal/adapter/ #   inbound http+grpc, outbound pg/redis/kafka/bcrypt
│   │   ├── migrations/       #   embedded SQL (users, outbox)
│   │   └── cmd/server/       #   composition root + migrate subcommand
│   ├── gateway/              # Edge reverse-proxy
│   ├── notification/         # Kafka consumer (fan-out)
│   └── audit/                # Kafka consumer (fan-out)
├── deploy/
│   ├── docker/               # multi-stage Dockerfile + docker-compose (local stack)
│   ├── helm/                 # Helm chart(s)
│   ├── k8s/                  # Kustomize base + dev/staging/prod overlays
│   ├── istio/                # Gateway/VirtualService/DestinationRule/Auth
│   └── terraform/            # AWS/EKS modules + per-env stacks
├── observability/            # otel-collector, prometheus rules
├── test/load/                # k6 load scripts
├── ci/jenkins/               # Jenkins pipeline
└── docs/                     # ← you are here: design, ADRs, runbooks, guides, security
```

A documentation map lives at **[docs/README.md](docs/README.md)**.

## Quickstart

### Prerequisites

- Docker + Docker Compose (the local stack runs everything in containers)
- Go 1.25+ (only needed to run services outside Docker or run tests)
- `make`, `curl`, and `jq` (for the walkthrough)

### Bring up the full stack

```bash
make up          # builds images and starts datastores + observability + all 4 services
make logs        # tail everything
```

This starts: PostgreSQL (`:5432`), Redis (`:6379`), Kafka (`:9092`), the OTel collector (`:4317`), and all four services. Observability UIs:

| UI | URL | Credentials |
| --- | --- | --- |
| Grafana | http://localhost:3000 | `admin` / `admin` |
| Prometheus | http://localhost:9090 | — |
| Jaeger | http://localhost:16686 | — |
| Gateway (edge API) | http://localhost:8000 | — |
| User REST (direct) | http://localhost:8080 | — |

### End-to-end walkthrough

The gateway exposes a **dev-only** `/auth/token` endpoint so the stack is demoable without an external IdP. The body lets you choose the subject, roles, and the RBAC permissions baked into the JWT.

**1. Mint a token with both user permissions:**

```bash
TOKEN=$(curl -s -X POST http://localhost:8000/auth/token \
  -H 'Content-Type: application/json' \
  -d '{
        "subject": "demo-admin",
        "email": "admin@example.com",
        "roles": ["admin"],
        "permissions": ["users:read", "users:write"]
      }' | jq -r .access_token)
echo "$TOKEN"
```

**2. Create a user (requires `users:write`):**

```bash
USER_ID=$(curl -s -X POST http://localhost:8000/api/v1/users \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
        "email": "alice@example.com",
        "full_name": "Alice Example",
        "password": "S3cure-Passw0rd!",
        "roles": ["user"]
      }' | jq -r .id)
echo "created: $USER_ID"
```

This single call writes the `users` row **and** a `platform.user.created.v1` outbox row in one transaction; the relay then publishes a CloudEvents envelope to Kafka topic `user.events.v1`.

**3. Get the user (requires `users:read`; first read warms the Redis cache):**

```bash
curl -s http://localhost:8000/api/v1/users/$USER_ID \
  -H "Authorization: Bearer $TOKEN" | jq
```

**4. List users (cursor pagination):**

```bash
curl -s "http://localhost:8000/api/v1/users?page_size=20&order=desc" \
  -H "Authorization: Bearer $TOKEN" | jq
```

### Observe what just happened

- **Trace (Jaeger):** open http://localhost:16686, select service `gateway` or `user-service`, and find the create request. The trace spans `gateway → user-service → postgres → kafka`, continuing into `notification`/`audit` because W3C trace context is propagated in Kafka headers.
- **Metrics (Grafana):** http://localhost:3000 → the RED dashboard shows `http_server_requests_total` and `http_server_request_duration_seconds`; the outbox panel tracks `user_outbox_events_published_total` and `user_outbox_pending_events`.
- **Logs (Loki):** in Grafana Explore, query by the `trace_id` from the Jaeger trace to see the exact JSON log lines for that request across services.
- **Event consumption:** `make logs` shows `notification` and `audit` each receiving the `platform.user.created.v1` event in their own consumer group (true fan-out), deduplicated by CloudEvents `id`.

Tear down with `make down` (keeps volumes) or `make nuke` (deletes volumes).

## Running Tests

```bash
make test              # unit tests, race detector, atomic coverage → coverage.out
make cover             # open the HTML coverage report
make test-integration  # integration tests (needs Docker; testcontainers)
make bench             # benchmarks
```

Load testing with k6 (script in `test/load/`):

```bash
k6 run test/load/users_smoke.js
```

Quality gates (what CI runs on every PR): `make ci` → `tidy vet lint test`. Vulnerability scanning: `make vuln` (govulncheck) and `make sbom` (CycloneDX). See [Testing Strategy](#testing-strategy).

## Deployment

The progression is **Docker → Kubernetes (Helm/Kustomize) → Istio → Terraform/EKS**. Full detail in [docs/guides/disaster-recovery.md](docs/guides/disaster-recovery.md), [docs/guides/scaling.md](docs/guides/scaling.md), and the deployment diagrams in [docs/architecture/diagrams.md](docs/architecture/diagrams.md).

**Build & containers:**

```bash
make build           # static binaries into ./bin
make docker-build    # multi-stage distroless images for all services
```

**Kubernetes via Kustomize overlays:**

```bash
kubectl apply -k deploy/k8s/overlays/dev      # or staging / prod
```

**Kubernetes via Helm:**

```bash
helm upgrade --install user-service deploy/helm/platform-service \
  -f deploy/helm/platform-service/values.yaml --namespace platform --create-namespace
```

**Cloud infrastructure (Terraform / AWS EKS):**

```bash
cd deploy/terraform/environments/prod
terraform init && terraform plan && terraform apply
```

This provisions VPC, EKS, RDS PostgreSQL, ElastiCache Redis, MSK Kafka, IAM/IRSA, and monitoring. The rationale for EKS over ECS/serverless is in [ADR-0007](docs/adr/0007-aws-eks.md).

## System Design

- **[High-Level Design (HLD)](docs/system-design/hld.md)** — business context, functional & non-functional requirements with concrete targets, capacity estimates, and key decisions.
- **[Distributed Systems Concepts](docs/system-design/distributed-systems.md)** — CAP positioning, consistency, idempotency, retries/backoff/jitter, DLQs, tracing, circuit breakers, bulkheads, sagas, outbox, CQRS/event-sourcing readiness — each mapped to where it lives in *this* codebase.
- **[Architecture Decision Records](docs/adr/)** — the eight load-bearing decisions.

## Scalability

The architecture is designed to evolve from a single replica to millions of users without a rewrite: stateless services scale horizontally behind the gateway, reads scale via Redis cache-aside and PostgreSQL read replicas, writes scale via sharding by user id / tenant, and the event backbone scales via Kafka partitioning. The full tiered analysis (1K → 100K → 1M → 10M users) with cost/complexity trade-offs is in **[docs/system-design/scalability.md](docs/system-design/scalability.md)**; the operational knobs are in **[docs/guides/scaling.md](docs/guides/scaling.md)**.

## Security

JWT-based authentication (HS256 now, RS256/OIDC-ready) with RBAC permission checks at both the edge and the service (defense in depth), mTLS enforced by Istio, default-deny network policies, distroless non-root images, and a hardened supply chain (SBOM, signing, scanning).

- **[Security overview](docs/security/README.md)**
- **[OWASP Top 10 / API Top 10 mapping](docs/security/owasp-top10.md)**
- **[STRIDE threat model](docs/security/threat-model.md)**
- Vulnerability reporting: see [SECURITY.md](SECURITY.md).
- Auth design rationale: [ADR-0008](docs/adr/0008-jwt-rbac-auth.md).

## Observability

Three signals, one correlation key (`trace_id`):

- **Traces** — OpenTelemetry → OTLP → collector → Jaeger, continued across HTTP, gRPC, and Kafka.
- **Metrics** — Prometheus scrapes `:9091/metrics`. Key series: `http_server_requests_total{method,route,status}`, `http_server_request_duration_seconds` (histogram), `grpc_server_handled_total{method,code}`, and `user_outbox_{events_published_total,publish_errors_total,pending_events}`.
- **Logs** — JSON via slog → Promtail → Loki, joined to traces in Grafana.

SLOs: **99.9% availability**; read latency **p95 < 200 ms / p99 < 500 ms**. Multi-window burn-rate alerts and recording rules ship in `observability/prometheus/`. Alert-to-action mappings are in the [runbooks](docs/runbooks/README.md). Rationale for the traces-vs-metrics split: [ADR-0004](docs/adr/0004-observability-stack.md).

## Testing Strategy

| Layer | What | How |
| --- | --- | --- |
| Domain | Invariants, value objects, events | Pure unit tests (`*_test.go`), no infra |
| Application | Use cases, cache-aside, event staging | Unit tests with fakes/mocks against ports |
| Adapters | Repository, gRPC server | Integration tests (`-tags=integration`, testcontainers) |
| End-to-end | Full request + event flow | Local stack walkthrough above |
| Performance | Throughput & latency | k6 scripts in `test/load/` |
| Security | Vulns & supply chain | govulncheck, Trivy, CycloneDX SBOM in CI |

All unit tests run with the race detector and atomic coverage. The domain's zero-infra rule keeps the bulk of business logic testable without Docker.

## Screenshots

> The images below are **illustrative SVG mockups** of what each tool shows for
> a single request flowing through the platform. To use real captures from your
> own stack, run `make up`, follow [docs/assets/README.md](docs/assets/README.md),
> and swap the `.svg` links for your `.png` files.

**Grafana — Service Overview (RED): rate, errors, duration per route.**

![Grafana RED dashboard](docs/assets/grafana-red.svg)

**Jaeger — one end-to-end trace spanning gateway → user-service → PostgreSQL → Kafka → notification.**

![Jaeger end-to-end trace](docs/assets/jaeger-trace.svg)

**Loki — JSON logs filtered by `trace_id`, correlating the same request across services.**

![Loki logs by trace_id](docs/assets/loki-logs.svg)

## Roadmap

- **OIDC/JWKS verification** at the edge to replace the dev HS256 signer (path already designed; see [ADR-0008](docs/adr/0008-jwt-rbac-auth.md)).
- **CQRS read model** for `users` projections fed off `user.events.v1` (the outbox + event log make this incremental; see [distributed-systems.md](docs/system-design/distributed-systems.md)).
- **Schema registry + Protobuf event payloads** to harden event contracts beyond JSON.
- **Active-active multi-region** with conflict-free write routing (see [scalability.md](docs/system-design/scalability.md) and [disaster-recovery.md](docs/guides/disaster-recovery.md)).
- **Automated DLQ replay tooling** for poison events.
- **End-to-end contract tests** between producer and consumer services.

## License & Author

- **License:** [MIT](LICENSE) © Jahidul Mallick
- **Author:** Jahidul Mallick ([@jahidul-mallick](https://github.com/jahidul-mallick))
- **Contributing:** see [CONTRIBUTING.md](CONTRIBUTING.md)

### Acknowledgements

Built on the shoulders of the Go community and the CNCF ecosystem: chi, pgx, go-redis, franz-go, golang-jwt, OpenTelemetry, Prometheus, Grafana/Loki, Jaeger, Kafka, Istio, and Kubernetes.
