# ADR-0008: JWT Authentication + RBAC Authorization (HS256 now, OIDC-ready)

- **Status:** accepted
- **Date:** 2026-06-08
- **Deciders:** Platform engineering, Security
- **Tags:** security, auth

## Context and Problem Statement

Every request must be authenticated and authorized. In a microservices topology we want **stateless** auth (no per-request lookup to a session store), enforced at multiple layers (defense in depth), with fine-grained permissions. We also need the stack to be **runnable locally without standing up a full IdP**, while keeping a clean upgrade path to production-grade asymmetric, IdP-issued tokens.

## Decision Drivers

- Stateless verification (scale horizontally without a shared session store).
- Defense in depth: validate at the edge *and* in services.
- Fine-grained authorization (permissions, not just roles).
- Frictionless local development; production-grade upgrade path.

## Considered Options

1. **JWT (HS256 now, RS256/OIDC-ready) + RBAC permissions.**
2. **Opaque tokens + introspection** (stateful, central auth lookup per request).
3. **Session cookies** (server-side sessions).

## Decision Outcome

Chosen option: **JWT + RBAC**.

- **AuthN:** `pkg/auth` issues and verifies JWTs. The gateway validates the token at the **edge** (`POST /auth/token` mints a dev token, non-prod only), and the user-service **independently re-validates** it (`httpx.Authenticator`) — defense in depth.
- **AuthZ (RBAC):** the user router (`services/user/internal/adapter/inbound/http/router.go`) guards routes with permission checks — `users:write` for create/update/delete, `users:read` for get/list — via `httpx.RequirePermission(...)`. Permissions are carried as JWT claims; roles map to permissions in the IdP.
- **Algorithm:** **HS256** today (symmetric, `JWT_SIGNING_KEY`) for a self-contained demo; the verifier is structured to move to **RS256 + OIDC/JWKS** (asymmetric, issuer-published keys) with no change to the RBAC enforcement.
- Config: `JWT_ISSUER`, `JWT_AUDIENCE`, `JWT_ACCESS_TTL` (15m default), `AUTH_ENABLED` (always true in prod).

### Consequences

**Positive**
- Stateless verification — any pod can validate a token; no session store on the hot path.
- Defense in depth — edge and service both enforce.
- Permission-level RBAC is finer-grained than role-only checks and lives next to the routes it protects.
- Local dev needs no external IdP.

**Negative / Trade-offs**
- HS256 shares a secret between issuer and verifiers — acceptable for the demo, **not** for multi-issuer production (hence the RS256/OIDC path).
- JWT revocation is hard before expiry; mitigated by short TTLs (15m) and the OIDC upgrade.
- Token claims (permissions) can grow; keep them lean.

**Neutral / Follow-ups (the OIDC path):**
- Replace the dev signer with an external OIDC issuer; verify RS256 signatures against the issuer's **JWKS** endpoint; validate `iss`/`aud`/`exp`.
- Add refresh-token handling and (optionally) a short-TTL denylist for revocation.
- mTLS (Istio) authenticates *service identity*; JWT authenticates *the end user* — the two are complementary.

## Pros and Cons of the Options

### JWT + RBAC
- Good: stateless, defense-in-depth, fine-grained, OIDC-ready.
- Bad: revocation pre-expiry; HS256 secret-sharing until RS256.

### Opaque tokens + introspection
- Good: easy revocation, central control.
- Bad: per-request introspection call (latency + a dependency on the hot path); harder to scale.

### Session cookies
- Good: simple for browser apps; easy revocation.
- Bad: server-side session state breaks statelessness; poor fit for service-to-service and mobile/API clients.

## Links

- Auth library: `pkg/auth`; middleware: `pkg/httpx`.
- Route guards: `services/user/internal/adapter/inbound/http/router.go`.
- Security treatment: [OWASP mapping](../security/owasp-top10.md), [threat model](../security/threat-model.md).
- mTLS (service identity): [mesh diagram](../architecture/diagrams.md#service-mesh--mtls--traffic).
