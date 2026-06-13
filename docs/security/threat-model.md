# Threat Model (STRIDE)

> A STRIDE threat model for the platform: trust boundaries, the threats at each, and the mitigations already in place or planned. Pairs with the [security overview](README.md) and [OWASP mapping](owasp-top10.md).

- [Scope & Assumptions](#scope--assumptions)
- [Trust Boundary Diagram](#trust-boundary-diagram)
- [Assets](#assets)
- [STRIDE Analysis by Boundary](#stride-analysis-by-boundary)
- [STRIDE Summary Table](#stride-summary-table)
- [Residual Risks](#residual-risks)

## Scope & Assumptions

- **In scope:** the four services, their datastores (PostgreSQL, Redis, Kafka), the gateway edge, the service mesh, and the CI/CD supply chain.
- **Assumptions:** production runs on EKS with Istio mTLS `STRICT` and default-deny `NetworkPolicy`; secrets come from a manager; TLS terminates at ingress. The dev `/auth/token` endpoint and dev signing key are **disabled in production**.
- **Out of scope:** the external IdP's internal security, the cloud provider's substrate, physical security.

## Trust Boundary Diagram

```mermaid
flowchart TB
    subgraph UNTRUSTED["Untrusted: Internet"]
        CL([API Client / Attacker])
    end

    subgraph EDGE["Trust Boundary 1: Edge (DMZ)"]
        ING[Ingress + TLS]
        GW[gateway: JWT validate, rate limit]
    end

    subgraph MESH["Trust Boundary 2: Service Mesh (mTLS STRICT, default-deny)"]
        US[user-service: authN + RBAC]
        N[notification]
        A[audit]
    end

    subgraph DATA["Trust Boundary 3: Data tier (private subnets, encrypted)"]
        PG[(PostgreSQL)]
        RD[(Redis)]
        K[(Kafka)]
    end

    subgraph SUPPLY["Trust Boundary 4: Supply chain / CI-CD"]
        CI[CI: scan, SBOM, sign]
        REG[(Signed images)]
    end

    CL -->|HTTPS + JWT| ING --> GW
    GW -->|mTLS| US
    US -->|mTLS / TLS| PG
    US -->|TLS| RD
    US -->|TLS| K
    K --> N
    K --> A
    CI --> REG --> MESH
```

## Assets

| Asset | Why it matters |
| --- | --- |
| User PII (email, name) | Privacy / regulatory exposure |
| Password hashes | Credential theft if leaked |
| JWTs / signing key | Token forgery → full impersonation |
| Domain events (Kafka) | Tampering → wrong downstream actions; leakage → PII exposure |
| Audit log | Integrity is the whole point (compliance) |
| CI/CD artifacts | Supply-chain compromise → run attacker code |

## STRIDE Analysis by Boundary

### Boundary 1 — Edge (Internet → gateway)

- **Spoofing:** forged identity → *Mitigation:* JWT validation (signature, `iss`/`aud`/`exp`); TLS; OIDC/RS256 path removes shared-secret risk.
- **Tampering:** request/response modification → *Mitigation:* TLS in transit; JWT signature integrity.
- **Repudiation:** "I didn't do that" → *Mitigation:* structured access logs with `trace_id`; audit service.
- **Information disclosure:** verbose errors / headers → *Mitigation:* RFC-7807-style errors without internals; security-headers middleware.
- **Denial of service:** flood the edge → *Mitigation:* edge rate limiting (`RATE_LIMIT_RPS/BURST`), HTTP timeouts, HPA, WAF (deployment-level).
- **Elevation of privilege:** access without/with wrong perms → *Mitigation:* RBAC permission checks; dev token endpoint disabled in prod.

### Boundary 2 — Service Mesh (gateway → services, service → service)

- **Spoofing:** a rogue pod impersonates a service → *Mitigation:* Istio mTLS `STRICT` (cryptographic service identity); `AuthorizationPolicy` (who may call whom).
- **Tampering:** alter in-mesh traffic → *Mitigation:* mTLS integrity; default-deny `NetworkPolicy`.
- **Repudiation:** → *Mitigation:* distributed tracing spans every hop; per-service logs.
- **Information disclosure:** sniff east-west traffic → *Mitigation:* mTLS encryption; no plaintext east-west.
- **DoS:** one service overwhelms another → *Mitigation:* per-pod rate limit, bounded pools (bulkheads), Istio outlier-detection circuit breaking.
- **EoP:** lateral movement → *Mitigation:* default-deny network, least-privilege IRSA, isolated admin port `:9091`.

### Boundary 3 — Data Tier (services → datastores)

- **Spoofing:** unauthorized DB/cache/broker access → *Mitigation:* credentials from secrets manager; private subnets; mTLS/TLS; Kafka ACLs.
- **Tampering:** unauthorized data change → *Mitigation:* parameterized queries (no SQLi via pgx); single ACID write path; audit log of events.
- **Repudiation:** → *Mitigation:* outbox + immutable audit stream record every change.
- **Information disclosure:** data theft / leak → *Mitigation:* encryption at rest + in transit; **password hash never cached**; passwords bcrypt-only; logs scrubbed of secrets.
- **DoS:** exhaust DB connections → *Mitigation:* bounded pool, PgBouncer at scale, read replicas; managed-service HA.
- **EoP:** least-privilege DB roles (app role ≠ superuser); IRSA-scoped access.

### Boundary 4 — Supply Chain / CI-CD

- **Spoofing:** untrusted image deployed → *Mitigation:* **cosign** signing + verification; only CI produces release artifacts.
- **Tampering:** poisoned dependency / image → *Mitigation:* SBOM (CycloneDX), Trivy, `govulncheck`, pinned `go.sum`.
- **Repudiation:** → *Mitigation:* CI provenance, signed artifacts, version stamping (`pkg/version`).
- **Information disclosure:** secrets in build → *Mitigation:* no secrets in images/repo; `.env` git-ignored; secrets injected at runtime.
- **DoS:** n/a (build-time).
- **EoP:** compromised pipeline → *Mitigation:* least-privilege CI credentials, branch protection, `CODEOWNERS`.

## STRIDE Summary Table

| STRIDE | Primary mitigations |
| --- | --- |
| **S**poofing | JWT (→OIDC), Istio mTLS identity, signed images, TLS |
| **T**ampering | TLS/mTLS, parameterized SQL, ACID writes, SBOM + signing |
| **R**epudiation | Tracing (`trace_id`), structured logs, immutable audit stream |
| **I**nformation disclosure | Encryption in transit + at rest, bcrypt, secret-free cache/logs, minimal errors |
| **D**enial of service | Edge + per-pod rate limit, timeouts, bounded pools, circuit breaking, HPA |
| **E**levation of privilege | RBAC, default-deny network, least-privilege IAM/IRSA & DB roles, isolated admin port |

## Residual Risks

- **HS256 shared secret** (until OIDC/RS256) — anyone with the verify key can mint tokens. *Tracked:* [ADR-0008](../adr/0008-jwt-rbac-auth.md) / [roadmap](../../README.md#roadmap).
- **JWT revocation before expiry** is limited; mitigated by short TTL, fully solved by OIDC + denylist.
- **Permission-level (not object-level) authz** — fine-grained per-subject ownership checks are a planned addition.
- **Event payload integrity** relies on transport + idempotency, not a schema registry / signatures yet (planned).
- **PII in events/logs** — minimize fields and apply residency controls ([scalability.md](../system-design/scalability.md#data-residency)); review before adding sensitive fields.
