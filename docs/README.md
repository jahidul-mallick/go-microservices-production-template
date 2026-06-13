# Documentation

> The documentation map for **go-microservices-production-template**. Start with the [root README](../README.md) for the project pitch and quickstart; come here for the deep material — system design, decision records, runbooks, guides, and security.

## Start Here

- **[Root README](../README.md)** — pitch, architecture overview, quickstart + end-to-end walkthrough, deployment.
- **[Developer Onboarding](guides/onboarding.md)** — day-1: clone, `make up`, run, test, code tour, how to extend.

## System Design

| Doc | What it covers |
| --- | --- |
| [High-Level Design (HLD)](system-design/hld.md) | Business context, functional & non-functional requirements (with targets), capacity estimates, data model, API surface, key decisions. |
| [Distributed Systems Concepts](system-design/distributed-systems.md) | CAP, consistency, idempotency, retries/backoff, DLQs, tracing, circuit breakers, bulkheads, sagas, outbox, CQRS/event-sourcing readiness — mapped to this code. |
| [Scalability](system-design/scalability.md) | How the architecture evolves 1K → 10M users; sharding, replicas, caching, partitioning, multi-region, cost/complexity trade-offs. |

## Architecture

| Doc | What it covers |
| --- | --- |
| [Diagrams](architecture/diagrams.md) | C4 context/container, user-service hexagon, AWS/EKS deployment, Kubernetes, service mesh, CI/CD, request lifecycle, event flow, DR topology (all Mermaid). |

## Architecture Decision Records (ADRs)

MADR-format records of the load-bearing decisions. Template: [0000-template.md](adr/0000-template.md).

| ADR | Decision |
| --- | --- |
| [0001](adr/0001-hexagonal-architecture.md) | Hexagonal (ports & adapters) architecture |
| [0002](adr/0002-monorepo-single-module.md) | Single-module monorepo (with split criteria) |
| [0003](adr/0003-transactional-outbox.md) | Transactional outbox for reliable eventing |
| [0004](adr/0004-observability-stack.md) | Observability stack (OTel traces + Prometheus metrics + Loki logs) |
| [0005](adr/0005-rest-and-grpc.md) | REST at the edge, gRPC internally |
| [0006](adr/0006-kafka-event-backbone.md) | Kafka as the event backbone |
| [0007](adr/0007-aws-eks.md) | AWS EKS as the runtime platform |
| [0008](adr/0008-jwt-rbac-auth.md) | JWT + RBAC auth (HS256 now, OIDC-ready) |

## Operations

| Doc | What it covers |
| --- | --- |
| [Runbooks index](runbooks/README.md) | On-call playbooks (alert → action). |
| [Scaling Playbook](guides/scaling.md) | Operational knobs: HPA, pools, Kafka partitions, replicas, cache. |
| [Disaster Recovery](guides/disaster-recovery.md) | RTO/RPO, backup/restore, multi-region failover, game-day checklist. |

**Runbooks:** [Service Down](runbooks/service-down.md) · [High Error Rate](runbooks/high-error-rate.md) · [High Latency](runbooks/high-latency.md) · [Outbox Backlog](runbooks/outbox-backlog.md) · [Kafka Consumer Lag](runbooks/kafka-consumer-lag.md) · [Database Failover](runbooks/database-failover.md) · [Deploy Rollback](runbooks/deploy-rollback.md) · [Runaway Cost](runbooks/runaway-cost.md)

## Security

| Doc | What it covers |
| --- | --- |
| [Security Overview](security/README.md) | Defense-in-depth model; identity, network, runtime, data, detection. |
| [OWASP Top 10 Mapping](security/owasp-top10.md) | API + Web Top 10 → controls in this platform. |
| [Threat Model (STRIDE)](security/threat-model.md) | Trust boundaries, per-boundary threats, mitigations, residual risks. |

> Vulnerability **reporting** process: [SECURITY.md](../SECURITY.md) (repo root).

## Assets

- [Screenshots guide](assets/README.md) — exactly which dashboards/traces to capture and the filenames the README embeds.

## Contributing

- [CONTRIBUTING.md](../CONTRIBUTING.md) · [LICENSE](../LICENSE) (MIT, © Jahidul Mallick)
