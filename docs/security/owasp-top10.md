# OWASP Top 10 — Controls Mapping

> How this platform addresses the **OWASP API Security Top 10 (2023)** and the **OWASP Web Top 10 (2021)**. Each risk maps to concrete controls in this codebase, plus gaps tracked on the [roadmap](../../README.md#roadmap). See also the [security overview](README.md) and [threat model](threat-model.md).

## OWASP API Security Top 10 (2023)

| Risk | Control in this platform |
| --- | --- |
| **API1: Broken Object Level Authorization (BOLA)** | RBAC permission checks (`users:read`/`users:write`) on every route (`http/router.go`). Object access is gated by permission; the OIDC path adds subject-scoped checks for finer object-level authz. |
| **API2: Broken Authentication** | JWT validated at edge **and** service (defense in depth); short TTL (`JWT_ACCESS_TTL` 15m); issuer/audience validated (`JWT_ISSUER`/`JWT_AUDIENCE`); HS256→RS256/OIDC path ([ADR-0008](../adr/0008-jwt-rbac-auth.md)). Dev token endpoint disabled outside non-prod. |
| **API3: Broken Object Property Level Authorization** | DTOs are explicit allow-lists (`http/handler.go`) — clients can't set server-owned fields; the password hash and internal fields are never returned or cached. Update is a bounded `PATCH` with a fixed field set. |
| **API4: Unrestricted Resource Consumption** | Rate limiting at the edge and per-pod (`httpx.RateLimit`, `RATE_LIMIT_RPS`/`BURST`); bounded DB pool (`POSTGRES_MAX_CONNS`); keyset pagination caps result size; HTTP timeouts (`HTTP_READ/WRITE/IDLE_TIMEOUT`); HPA caps and Istio bounded retries. |
| **API5: Broken Function Level Authorization** | Distinct permissions for read vs write functions enforced via `RequirePermission` per route; mutating routes require `users:write`. |
| **API6: Unrestricted Access to Sensitive Business Flows** | Edge rate limiting + the gateway as the single hardened entry point; abuse patterns surface via observability ([runaway-cost](../runbooks/runaway-cost.md)). |
| **API7: Server Side Request Forgery (SSRF)** | The platform does not fetch user-supplied URLs; the gateway proxies only to fixed, configured internal backends (`USER_SERVICE_URL`), not arbitrary destinations. |
| **API8: Security Misconfiguration** | Security-headers middleware (`pkg/httpx`); 12-factor config with safe-but-clearly-insecure dev defaults (`AUTH_ENABLED` always true in prod, dev signing key obviously placeholder); distroless non-root images; default-deny `NetworkPolicy`; mTLS `STRICT`. |
| **API9: Improper Inventory Management** | Versioned APIs (`/api/v1`, `platform.*.v1` proto, versioned event types); SBOM (CycloneDX) inventories dependencies; admin endpoints isolated on `:9091` and not publicly exposed. |
| **API10: Unsafe Consumption of APIs** | Internal calls go over typed gRPC with mTLS to trusted, mesh-authenticated peers; event payloads are validated/deduped (by `ce-id`) before processing. |

## OWASP Web Top 10 (2021)

| Risk | Control in this platform |
| --- | --- |
| **A01: Broken Access Control** | RBAC permissions per route; defense-in-depth JWT validation; Istio `AuthorizationPolicy` constrains service-to-service calls. |
| **A02: Cryptographic Failures** | Passwords bcrypt-hashed (`BCRYPT_COST`); TLS in transit + mTLS in-mesh; encryption at rest (RDS/MSK/ElastiCache); secrets from a manager, never in images/logs. |
| **A03: Injection** | Parameterized queries via pgx (no string-built SQL) in the repository; input validated in the domain (`Email` value object, name length, status enum). |
| **A04: Insecure Design** | Hexagonal boundaries, transactional outbox (no dual-write), threat-modeled trust boundaries ([threat model](threat-model.md)), decisions recorded as [ADRs](../adr/). |
| **A05: Security Misconfiguration** | See API8 above — secure headers, hardened images, default-deny network, no debug surface in prod. |
| **A06: Vulnerable & Outdated Components** | `govulncheck` + Trivy in CI; single pinned `go.sum`; SBOM for inventory; Dependabot-friendly module. |
| **A07: Identification & Authentication Failures** | Stateless JWT with short TTL, issuer/audience checks; OIDC-ready; no home-grown session store; bcrypt with tunable cost resists offline cracking. |
| **A08: Software & Data Integrity Failures** | Images signed with **cosign**; SBOM attests contents; CI is the only path to release artifacts. |
| **A09: Security Logging & Monitoring Failures** | Structured JSON logs with `trace_id`, correlated to traces (Jaeger) and metrics (Prometheus); SLO/burn-rate alerts; audit service records an immutable event log. |
| **A10: Server-Side Request Forgery** | See API7 — no user-controlled outbound requests; fixed internal routing. |

## Known Gaps (tracked)

- **OIDC/JWKS** verification replaces the dev HS256 signer (today HS256 shares a secret; fine for the demo, not multi-issuer prod). See [ADR-0008](../adr/0008-jwt-rbac-auth.md) and the [roadmap](../../README.md#roadmap).
- **Object-level (per-subject) authorization** beyond permission-level RBAC — natural to add once subject claims drive ownership checks.
- **Schema registry + signed event payloads** to harden event-contract integrity (API10/A08).
