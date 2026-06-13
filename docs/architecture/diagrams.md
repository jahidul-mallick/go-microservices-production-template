# Architecture Diagrams

> All diagrams are Mermaid and render natively on GitHub. Each is preceded by a short explanation. For the narrative behind these choices see the [HLD](../system-design/hld.md) and the [ADRs](../adr/).

- [C4 — System Context](#c4--system-context)
- [C4 — Container](#c4--container)
- [Component — User-Service Hexagon](#component--user-service-hexagon)
- [Deployment — AWS / EKS](#deployment--aws--eks)
- [Kubernetes Architecture](#kubernetes-architecture)
- [Service Mesh — mTLS & Traffic](#service-mesh--mtls--traffic)
- [CI/CD Flow](#cicd-flow)
- [Request Lifecycle](#request-lifecycle)
- [Event Flow](#event-flow)
- [Disaster Recovery Topology](#disaster-recovery-topology)

## C4 — System Context

The platform is a self-contained system serving API clients and observed by operators. In production it validates tokens against an external OIDC provider; locally the gateway mints dev tokens. All telemetry flows to observability backends.

```mermaid
C4Context
    title System Context

    Person(client, "API Client", "Web/mobile/service")
    Person(operator, "Operator / SRE")

    System(api, "Microservices Platform", "Gateway + user/notification/audit")

    System_Ext(idp, "Identity Provider", "OIDC (prod)")
    System_Ext(obs, "Observability", "Jaeger, Prometheus, Loki, Grafana")

    Rel(client, api, "REST/JSON, JWT", "HTTPS")
    Rel(operator, obs, "Dashboards / alerts")
    Rel(api, idp, "Validate JWT / JWKS", "OIDC")
    Rel(api, obs, "OTLP traces, metrics scrape, JSON logs")
```

## C4 — Container

The runtime containers and their data dependencies. The gateway is the only public ingress; the user-service owns PostgreSQL, Redis, and the Kafka producer side; consumers each own a consumer group.

```mermaid
C4Container
    title Container Diagram

    Person(client, "API Client")

    System_Boundary(c, "Platform") {
        Container(gw, "gateway", "Go / chi", "Edge: routing, JWT, rate limit, /auth/token (dev)")
        Container(user, "user-service", "Go / hexagonal", "REST :8080, gRPC :9090, admin :9091")
        Container(notif, "notification", "Go", "Consumer group: notification")
        Container(audit, "audit", "Go", "Consumer group: audit")

        ContainerDb(pg, "PostgreSQL", "RDBMS", "users + outbox")
        ContainerDb(redis, "Redis", "Cache", "cache-aside reads")
        ContainerQueue(kafka, "Kafka", "Log", "user.events.v1")
    }

    Rel(client, gw, "HTTPS + JWT")
    Rel(gw, user, "REST / gRPC")
    Rel(user, pg, "entity + outbox in 1 tx", "pgx")
    Rel(user, redis, "cache-aside")
    Rel(user, kafka, "relay publishes outbox")
    Rel(kafka, notif, "consume")
    Rel(kafka, audit, "consume")
```

## Component — User-Service Hexagon

The reference service is strictly hexagonal: the **domain** at the center imports no infrastructure; the **application** layer orchestrates use cases against **ports** (interfaces); **adapters** implement those ports (inbound drive the app, outbound are driven by it). Dependencies point inward. See [ADR-0001](../adr/0001-hexagonal-architecture.md).

```mermaid
flowchart TB
    subgraph INBOUND["Inbound Adapters (drive)"]
        HTTP["HTTP / chi<br/>/api/v1/users"]
        GRPC["gRPC<br/>platform.user.v1"]
    end

    subgraph APP["Application Layer"]
        UC["Use cases:<br/>Create / Get / Update / Delete / List<br/>cache-aside reads · stages events"]
    end

    subgraph DOMAIN["Domain (no infra imports)"]
        AGG["User aggregate · Email VO · Status<br/>invariants · domain events · ports"]
    end

    subgraph PORTS["Ports (interfaces)"]
        RP["Repository"]
        CP["Cache"]
        EP["EventPublisher"]
        HP["PasswordHasher"]
    end

    subgraph OUTBOUND["Outbound Adapters (driven)"]
        PG["Postgres repo<br/>entity + outbox (1 tx)"]
        RC["Redis cache<br/>(omits password hash)"]
        KP["Kafka publisher<br/>CloudEvents + trace ctx"]
        BC["bcrypt hasher"]
    end

    HTTP --> UC
    GRPC --> UC
    UC --> AGG
    UC --> RP
    UC --> CP
    UC --> EP
    UC --> HP
    RP -.implemented by.-> PG
    CP -.implemented by.-> RC
    EP -.implemented by.-> KP
    HP -.implemented by.-> BC
    PG --> RELAY["Outbox relay<br/>FOR UPDATE SKIP LOCKED"]
    RELAY --> KP
```

## Deployment — AWS / EKS

Terraform provisions a VPC, an EKS cluster (managed node groups), and managed data services (RDS PostgreSQL Multi-AZ, ElastiCache Redis, MSK Kafka). Pods assume IAM roles via IRSA; ingress arrives through an ALB / NGINX Ingress into the Istio mesh. Modules live in `deploy/terraform/modules/`.

```mermaid
flowchart TB
    Internet([Internet]) --> R53[Route 53]
    R53 --> ALB[ALB / NGINX Ingress]

    subgraph VPC["AWS VPC (multi-AZ)"]
        subgraph PUB["Public subnets"]
            ALB
        end
        subgraph EKS["EKS - private subnets"]
            subgraph NG["Managed node groups"]
                GWP[gateway pods]
                USP[user-service pods]
                NP[notification pods]
                AP[audit pods]
            end
        end
        RDS[(RDS PostgreSQL<br/>Multi-AZ + replicas)]
        EC[(ElastiCache Redis)]
        MSK[(MSK Kafka)]
    end

    ALB --> GWP
    GWP --> USP
    USP --> RDS
    USP --> EC
    USP --> MSK
    MSK --> NP
    MSK --> AP
    USP -.IRSA.-> IAM[IAM roles]
```

## Kubernetes Architecture

Workloads run in a `platform` namespace with the Istio sidecar injected; observability runs in its own namespace. Ingress terminates at NGINX/ALB, enters the mesh, and HPAs scale each Deployment. Default-deny `NetworkPolicy` governs east-west traffic.

```mermaid
flowchart TB
    subgraph CL["Kubernetes Cluster"]
        ING[Ingress: NGINX / ALB]

        subgraph NSP["namespace: platform (istio-injection=enabled)"]
            GWsvc[Service: gateway] --> GWdep[Deployment: gateway + envoy]
            USsvc[Service: user-service] --> USdep[Deployment: user-service + envoy]
            Ndep[Deployment: notification + envoy]
            Adep[Deployment: audit + envoy]
            HPA1[[HPA: CPU/RPS]] -.scales.-> GWdep
            HPA2[[HPA: CPU/RPS]] -.scales.-> USdep
            NETPOL[[NetworkPolicy: default-deny]]
        end

        subgraph NSO["namespace: observability"]
            OTELC[otel-collector]
            PROM[Prometheus]
            LOKI[Loki]
            GRAF[Grafana]
            JAEG[Jaeger]
        end
    end

    ING --> GWsvc
    GWdep --> USsvc
    USdep -.OTLP.-> OTELC
    OTELC --> JAEG
    PROM -. scrape :9091/metrics .-> USdep
    USdep -. JSON logs .-> LOKI
    GRAF --> PROM
    GRAF --> LOKI
    GRAF --> JAEG
```

## Service Mesh — mTLS & Traffic

Istio enforces `STRICT` mTLS for all in-mesh traffic via `PeerAuthentication`, routes with `VirtualService`, and applies circuit breaking (outlier detection) + load-balancing policy via `DestinationRule`. `AuthorizationPolicy` enforces who may call whom. Traffic shifting (canary / blue-green) is expressed as weighted subsets. Manifests in `deploy/istio/`.

```mermaid
flowchart LR
    GW[istio-ingressgateway] -->|VirtualService route| GWsvc[gateway]
    GWsvc -->|mTLS STRICT| USv1[user-service v1 90%]
    GWsvc -->|mTLS STRICT| USv2[user-service v2 10% canary]

    subgraph POLICY["Istio policy"]
        PA[PeerAuthentication: STRICT mTLS]
        DR["DestinationRule:<br/>outlier detection (circuit breaker)<br/>subsets v1/v2"]
        AP["AuthorizationPolicy:<br/>gateway → user-service only"]
    end

    USv1 -. ejected on consecutive 5xx .-> DR
```

## CI/CD Flow

On every PR, GitHub Actions runs the quality gate (`make ci`: tidy/vet/lint/test), then security scanning. On a tagged release, images are built (multi-stage distroless), an SBOM is produced (CycloneDX), images are signed (cosign), pushed to GHCR, and deployed per-environment via Kustomize/Helm with Istio traffic shifting. Workflows: `.github/workflows/{ci,release,security}.yml`; Jenkins alternative in `ci/jenkins/`.

```mermaid
flowchart LR
    DEV[Push / PR] --> CI{ci.yml}
    CI -->|tidy/vet/lint| Q[Quality gate]
    Q -->|test -race + cover| T[Unit + integration]
    T --> SEC{security.yml}
    SEC -->|govulncheck| V[Vuln scan]
    SEC -->|Trivy| TR[Image scan]
    V --> TAG{Tag / release}
    TR --> TAG
    TAG -->|release.yml| B[Build distroless images]
    B --> SBOM[CycloneDX SBOM]
    SBOM --> SIGN[cosign sign]
    SIGN --> PUSH[Push GHCR]
    PUSH --> DEPLOY[Deploy: Kustomize/Helm + Istio shift]
    DEPLOY --> CANARY[Canary → promote / rollback]
```

## Request Lifecycle

A read request, end to end, with the spans that make up the distributed trace. Note context propagation through every hop (HTTP, gRPC, DB) and the cache-aside branch.

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant ING as Ingress/Istio
    participant GW as gateway
    participant US as user-service
    participant RD as Redis
    participant PG as PostgreSQL

    C->>ING: GET /api/v1/users/{id} (JWT)
    ING->>GW: mTLS, route [span: ingress]
    GW->>GW: validate JWT, rate limit [span: gateway]
    GW->>US: GET (trace ctx propagated) [span: gateway→user]
    US->>US: authz: require users:read [span: handler]
    US->>RD: GET user:{id} [span: cache]
    alt cache hit
        RD-->>US: cached projection
    else cache miss
        US->>PG: SELECT ... WHERE id=$1 [span: db]
        PG-->>US: row
        US->>RD: SET user:{id} (no password hash)
    end
    US-->>GW: 200 JSON
    GW-->>C: 200 JSON
    Note over C,PG: One trace_id spans all spans; logs carry it for correlation.
```

## Event Flow

A write request and the asynchronous fan-out. The entity and the outbox row commit in one transaction; the relay publishes at-least-once; consumers dedupe by CloudEvents id and continue the same trace.

```mermaid
sequenceDiagram
    autonumber
    participant C as Client
    participant US as user-service
    participant PG as PostgreSQL
    participant RLY as Outbox Relay
    participant K as Kafka (user.events.v1)
    participant N as notification
    participant A as audit

    C->>US: POST /api/v1/users
    US->>PG: BEGIN; INSERT users; INSERT outbox; COMMIT
    PG-->>US: committed (state + event durable together)
    US-->>C: 201 Created (+ Location)

    loop every OUTBOX_POLL_INTERVAL
        RLY->>PG: SELECT ... WHERE published_at IS NULL<br/>FOR UPDATE SKIP LOCKED
        PG-->>RLY: unpublished rows
        RLY->>K: produce CloudEvents (key=user id, trace ctx in headers)
        K-->>RLY: ack
        RLY->>PG: UPDATE SET published_at = now()
    end

    K-->>N: deliver (group: notification)
    N->>N: dedupe by ce-id; process (continues trace)
    K-->>A: deliver (group: audit)
    A->>A: dedupe by ce-id; append audit log
    Note over N,A: at-least-once + idempotent ⇒ effectively once per consumer
```

## Disaster Recovery Topology

Active-passive across two regions. The primary serves all traffic; state replicates to a warm standby (RDS cross-region replica/snapshots, Kafka MirrorMaker, Redis re-warm on cutover). Failover promotes the standby and flips Route 53. RTO/RPO and the runbook are in the [DR guide](../guides/disaster-recovery.md).

```mermaid
flowchart TB
    R53[Route 53<br/>health-checked failover]

    subgraph PRI["Primary region (active)"]
        EKS1[EKS workloads]
        RDS1[(RDS primary)]
        MSK1[(MSK)]
        EC1[(ElastiCache)]
        EKS1 --> RDS1
        EKS1 --> MSK1
        EKS1 --> EC1
    end

    subgraph SEC["Standby region (passive)"]
        EKS2[EKS workloads - scaled down]
        RDS2[(RDS cross-region replica)]
        MSK2[(MSK)]
        EC2[(ElastiCache - cold)]
    end

    R53 -->|normal| PRI
    R53 -. failover .-> SEC
    RDS1 ==>|async replication| RDS2
    MSK1 ==>|MirrorMaker 2| MSK2
```
