# Security Overview

> How this platform is secured, defense-in-depth, from the supply chain to the runtime to the data. For vulnerability **reporting**, see [SECURITY.md](../../SECURITY.md) at the repo root.

- [Security Model at a Glance](#security-model-at-a-glance)
- [Identity & Access](#identity--access)
- [Network & Transport](#network--transport)
- [Runtime & Supply Chain](#runtime--supply-chain)
- [Data Protection](#data-protection)
- [Detection & Response](#detection--response)
- [Deeper Reading](#deeper-reading)

## Security Model at a Glance

Defense in depth across five layers:

```mermaid
flowchart TB
    subgraph L1["Supply chain"]
        A["SBOM (CycloneDX) · cosign signing · Trivy · govulncheck · pinned deps"]
    end
    subgraph L2["Network / transport"]
        B["TLS edge · mTLS STRICT in-mesh (Istio) · default-deny NetworkPolicy"]
    end
    subgraph L3["Identity / access"]
        C["JWT (HS256→OIDC) authN at edge + service · RBAC permissions · IAM/IRSA"]
    end
    subgraph L4["Runtime"]
        D["Distroless non-root images · read-only FS · least-privilege · secrets from manager"]
    end
    subgraph L5["Data"]
        E["Encryption in transit + at rest · bcrypt passwords · secrets never logged/cached"]
    end
    L1 --> L2 --> L3 --> L4 --> L5
```

## Identity & Access

- **Authentication:** JWT bearer tokens validated at **both** the edge (gateway) and the service (user-service) — defense in depth. HS256 today, RS256/OIDC-ready. The dev `POST /auth/token` is **non-prod only**. See [ADR-0008](../adr/0008-jwt-rbac-auth.md).
- **Authorization (RBAC):** permission checks per route — `users:write` for mutations, `users:read` for queries (`services/user/internal/adapter/inbound/http/router.go`). Permissions ride in JWT claims; roles map to permissions in the IdP.
- **Service identity:** Istio mTLS authenticates *which service* is calling; JWT authenticates *which user*. Complementary.
- **Cloud access:** pods get least-privilege AWS permissions via **IRSA** (no long-lived keys).

## Network & Transport

- **TLS** terminates at the edge (ingress).
- **mTLS `STRICT`** for all in-mesh traffic via Istio `PeerAuthentication` — no plaintext east-west.
- **Default-deny `NetworkPolicy`** — pods can only talk to explicitly allowed peers; the admin port (`:9091`, health/metrics/pprof) is not exposed publicly.
- **`AuthorizationPolicy`** (Istio) constrains who may call whom (e.g. only the gateway may call the user-service's public API).

## Runtime & Supply Chain

- **Distroless, non-root** multi-stage images (`deploy/docker/Dockerfile`) — minimal attack surface, no shell, low CVE count.
- **Secrets** come from a secrets manager (External Secrets / cloud secret manager), **never** baked into images or committed env files (`.env` is git-ignored and dev-only).
- **Supply-chain scanning:** `govulncheck` (`make vuln`), Trivy image scanning, **CycloneDX SBOM** (`make sbom` / syft), and **cosign** image signing in CI (`.github/workflows/security.yml`, `release.yml`).
- **Dependency hygiene:** single `go.sum` to audit; pinned, tidied dependencies.

## Data Protection

- **Passwords** are bcrypt-hashed (`adapter/outbound/security/bcrypt.go`, cost via `BCRYPT_COST`); plaintext is never stored, never logged.
- **Cache hygiene:** the Redis projection **omits the password hash** by design.
- **Logs** are structured and scrubbed of secrets; the password hash field is never logged.
- **Encryption:** in transit (TLS/mTLS) and at rest (RDS/ElastiCache/MSK encryption, EBS encryption).
- **PII & residency:** see [scalability.md → Data Residency](../system-design/scalability.md#data-residency) for the shard-by-region approach.

## Detection & Response

- **Observability** doubles as a detection surface: error-rate spikes, traffic anomalies, and cost anomalies can indicate abuse ([runaway-cost runbook](../runbooks/runaway-cost.md)).
- **Rate limiting** at the edge and per-pod blunts brute-force and abusive traffic.
- **Runbooks** cover incident response; security-flavored incidents (DDoS/abuse) escalate to security on-call.
- **Reporting:** responsible disclosure process in [SECURITY.md](../../SECURITY.md).

## Deeper Reading

- **[OWASP Top 10 / API Top 10 mapping](owasp-top10.md)** — each risk → the control here.
- **[STRIDE threat model](threat-model.md)** — trust boundaries, threats, mitigations.
- **[ADR-0008: JWT/RBAC](../adr/0008-jwt-rbac-auth.md)** — auth design + OIDC path.
