# Security Policy

## Supported Versions

| Version | Supported |
| ------- | --------- |
| `main`  | ✅ active  |
| latest release | ✅ critical & high fixes |
| older   | ❌         |

## Reporting a Vulnerability

**Do not open a public issue for security vulnerabilities.**

Email `security@platform.example` (or use GitHub's *Report a vulnerability*
private advisory flow). Include:

- a description and impact assessment,
- reproduction steps or a proof of concept,
- affected versions / components.

We aim to acknowledge within **2 business days** and provide a remediation
timeline within **7 days**. We follow coordinated disclosure and will credit
reporters unless anonymity is requested.

## Security Posture (defense in depth)

This template ships security controls at every layer; see
[`docs/security/`](docs/security/) for the full threat model.

| Layer | Controls |
| ----- | -------- |
| Edge | NGINX Ingress + Istio Gateway, TLS termination, WAF-ready, rate limiting |
| Service mesh | mTLS `STRICT` (PeerAuthentication), `AuthorizationPolicy` per service |
| AuthN | JWT (RS/HS256) validation, OAuth2/OIDC-ready |
| AuthZ | RBAC middleware (role/permission claims), least-privilege ServiceAccounts |
| Transport | TLS 1.2+ everywhere, HSTS, secure cookies |
| App | Input validation, parameterized SQL (no string concat), output encoding, OWASP ASVS alignment |
| Secrets | External Secrets Operator / cloud secrets managers; never in images or git; rotation runbook |
| Supply chain | `go.sum` verification, Dependabot, `govulncheck`, Trivy image scan, Cosign signing, SBOM (CycloneDX) |
| Runtime | Distroless non-root images, read-only rootfs, dropped capabilities, seccomp, NetworkPolicies (default-deny) |

## Hardening checklist for operators

- [ ] Replace all `dev-only-*` secrets and signing keys.
- [ ] Enable `PeerAuthentication: STRICT` mesh-wide.
- [ ] Apply default-deny `NetworkPolicy` per namespace.
- [ ] Turn on image signing verification (Cosign / Kyverno policy).
- [ ] Set `OTEL_TRACES_SAMPLER_RATIO` and scrub PII in span/log processors.
- [ ] Review `docs/security/owasp-top10.md` before go-live.
