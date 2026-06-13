# ADR-0005: REST at the Edge, gRPC Internally

- **Status:** accepted
- **Date:** 2026-06-08
- **Deciders:** Platform engineering
- **Tags:** architecture, api

## Context and Problem Statement

The platform must expose an API to external clients (browsers, mobile, third-party services) and also allow internal services to call each other efficiently. External and internal callers have different needs: external clients value ubiquity, human-readability, and zero tooling; internal callers value strong typing, performance, and code generation. Using one protocol for both forces a compromise.

## Decision Drivers

- External reach: anything that speaks HTTP/JSON can call us with no special client.
- Internal efficiency and contract safety: typed schemas, codegen, low overhead.
- Single domain core serving both transports without duplication.

## Considered Options

1. **REST (JSON) at the edge + gRPC (Protobuf) internally.**
2. **REST everywhere.**
3. **gRPC everywhere** (with gRPC-Web for browsers).

## Decision Outcome

Chosen option: **REST at the edge, gRPC internally**.

- The **inbound HTTP adapter** (`services/user/internal/adapter/inbound/http`, chi) exposes the public `/api/v1/users` REST surface through the gateway.
- The **inbound gRPC adapter** (`services/user/internal/adapter/inbound/grpc`) implements `platform.user.v1.UserService` for service-to-service calls.
- Both adapters are thin and call the **same application layer** — the domain core is transport-agnostic (see [ADR-0001](0001-hexagonal-architecture.md)), so there's no logic duplication.
- Contracts live in `api/proto/` (buf v2 workspace), generated into `api/gen/go`, linted with `buf lint`.

### Consequences

**Positive**
- External clients get a familiar REST/JSON API with no tooling; internal callers get typed, efficient gRPC with generated stubs.
- The hexagon means a second transport is just another adapter — no business-logic cost.
- Protobuf gives versioned, lint-checked internal contracts and a clear evolution story.

**Negative / Trade-offs**
- Two API surfaces to keep behaviorally consistent (mitigated by sharing the app layer).
- Mapping logic exists in both adapters (DTO ↔ domain, proto ↔ domain).
- gRPC adds operational considerations (HTTP/2, mesh config) for internal traffic.

**Neutral / Follow-ups**
- gRPC-Gateway transcoding could expose the gRPC service as REST automatically if we want to reduce the hand-written HTTP adapter later (the `grpc-gateway` dependency is already in the module graph transitively).

## Pros and Cons of the Options

### REST edge + gRPC internal
- Good: right protocol for each audience; shared core.
- Bad: two surfaces to maintain.

### REST everywhere
- Good: simplest, one surface.
- Bad: internal calls lose typing/codegen/perf; JSON over HTTP/1.1 is heavier for chatty service-to-service traffic.

### gRPC everywhere
- Good: one typed contract, efficient.
- Bad: browsers need gRPC-Web + proxy; external integrators face higher friction than plain REST. Edge ergonomics suffer.

## Links

- Proto definitions: `api/proto/platform/{common,user}/v1`.
- Codegen target: root `Makefile` (`proto`, `proto-lint`).
- Architecture: [HLD §9 API Surface](../system-design/hld.md#9-api-surface).
