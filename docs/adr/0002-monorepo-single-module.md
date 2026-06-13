# ADR-0002: Single-Module Monorepo

- **Status:** accepted
- **Date:** 2026-06-08
- **Deciders:** Platform engineering
- **Tags:** architecture, build

## Context and Problem Statement

We have four services plus a substantial shared platform library (`pkg/`) and generated Protobuf code. We must decide how to organize Go modules: one repo with one module, one repo with many modules (`go.work`), or many repos. The choice affects dependency management, refactoring speed, CI, and the cost of sharing code.

## Decision Drivers

- Atomic cross-cutting changes (touch a `pkg/` API and all callers in one PR/commit).
- Single source of truth for dependency versions (no version skew across services).
- Simple, fast CI for a small team / portfolio project.
- Avoid premature operational complexity.

## Considered Options

1. **Single module, monorepo** — one `go.mod` at the root covering `pkg/`, `api/`, and all `services/`.
2. **Multi-module monorepo** — per-service `go.mod` plus a `go.work` file.
3. **Multi-repo** — one repo per service + a shared library repo.

## Decision Outcome

Chosen option: **single module, monorepo** (`module github.com/jahidul-mallick/go-microservices-production-template`, Go 1.25). All services import the shared `pkg/` directly; one `go.mod`/`go.sum` governs every dependency version. The `Makefile` builds each service by package path (`./services/<svc>/cmd/server`).

### Consequences

**Positive**
- A change to a `pkg/` interface and all four call sites is one atomic, compilable commit.
- No dependency version skew; one `go.sum` to audit (security, `govulncheck`, SBOM).
- Trivial local dev: `make up` builds everything; one `go test ./...`.

**Negative / Trade-offs**
- All services share the same dependency graph; one can't pin an older library version independently.
- CI builds/tests everything by default (mitigated by Go's build cache; path-filtered CI possible later).
- Independent versioning/release of a single service requires tagging conventions, not module boundaries.

**Neutral / Follow-ups — when to split:**
Split into multiple modules (or repos) when **any** of these become true:
- A service needs an incompatible major version of a shared dependency.
- Teams own services independently and want isolated release cadence/permissions.
- Build/test times on the monorepo hurt iteration despite caching and path filters.
- A `pkg/` library matures enough to be versioned and consumed outside this repo.

The first step toward splitting is introducing `go.work` (multi-module monorepo) before going multi-repo, preserving atomic local development while gaining independent module versions.

## Pros and Cons of the Options

### Single module monorepo
- Good: atomic refactors, one dependency graph, simplest CI.
- Bad: no per-service version isolation.

### Multi-module monorepo (`go.work`)
- Good: independent module versions, still one repo for atomic local edits.
- Bad: more `go.mod` files to keep in sync; `go.work` is a dev-only convenience (CI must replace/`go work sync`).

### Multi-repo
- Good: hard ownership and release boundaries.
- Bad: cross-cutting changes span repos; version skew; heavier CI/release coordination — overkill here.

## Links

- Build targets: root `Makefile` (`build-%`, `SERVICES := user notification audit gateway`).
- Shared libraries: [HLD §6](../system-design/hld.md#6-high-level-architecture) and the repo tree in the [README](../../README.md#repository-structure).
