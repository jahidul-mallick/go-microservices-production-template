# ADR-0001: Hexagonal (Ports & Adapters) Architecture for Services

- **Status:** accepted
- **Date:** 2026-06-08
- **Deciders:** Platform engineering
- **Tags:** architecture

## Context and Problem Statement

Microservices accumulate cross-cutting infrastructure (HTTP, gRPC, SQL, cache, message bus) that, if allowed to leak into business logic, makes code hard to test, hard to change, and hard to reason about. We need an internal structure for the reference service (`user-service`) that keeps business rules isolated, testable without infrastructure, and able to swap technologies (e.g. Postgres → another store, Kafka → another bus) without rewriting the core.

## Decision Drivers

- Testability: domain logic must be unit-testable with no Docker/network.
- Replaceability: infrastructure choices must be swappable behind interfaces.
- Clarity of dependency direction: dependencies point inward, never outward.
- Demonstrate DDD tactical patterns (aggregate, value object, invariants, domain events).

## Considered Options

1. **Hexagonal / Ports & Adapters + DDD** (clean architecture).
2. **Layered/MVC** (controllers → services → DAOs).
3. **Transaction Script / anemic** (procedures over data structures).

## Decision Outcome

Chosen option: **Hexagonal + DDD**. The `user-service` is structured as:

- `internal/domain` — the `User` aggregate, `Email` value object, `Status`, invariants, domain events, and **ports** (interfaces). It imports **no infrastructure** (only `pkg/errors`, which is transport-agnostic).
- `internal/app` — use cases (Create/Get/Update/Delete/List) that orchestrate the domain against ports; cache-aside reads; staging of domain events.
- `internal/adapter/inbound` — HTTP (chi) and gRPC adapters that drive the app.
- `internal/adapter/outbound` — Postgres repository, Redis cache, Kafka publisher, bcrypt hasher that implement the ports.
- `internal/bootstrap` + `cmd/server` — composition root wiring concrete adapters to ports.

Dependencies point inward; the domain knows nothing about HTTP, SQL, or Kafka.

### Consequences

**Positive**
- Domain and application logic are unit-testable with fakes (`user_test.go`, `service_test.go`) — no infra required.
- Adapters are swappable: e.g. add a gRPC inbound without touching the domain; replace Redis behind the `Cache` port.
- The boundary makes the codebase a clear teaching reference for clean architecture.

**Negative / Trade-offs**
- More packages and indirection than a flat layout; small services pay a structure tax.
- Mapping between DTOs (adapter) and domain types is boilerplate.

**Neutral / Follow-ups**
- The other three services (gateway, notification, audit) are intentionally thinner — they don't need the full hexagon; the pattern is applied where domain complexity justifies it.

## Pros and Cons of the Options

### Hexagonal + DDD
- Good: isolation, testability, swappability, expresses the domain.
- Bad: more ceremony for trivial CRUD.

### Layered/MVC
- Good: familiar, less ceremony.
- Bad: business logic tends to leak into services that also know about SQL/HTTP; harder to test in isolation.

### Transaction Script / anemic
- Good: fastest to write for simple cases.
- Bad: invariants scatter; no real domain model; poor as it grows.

## Links

- Implements the structure described in [HLD §6](../system-design/hld.md#6-high-level-architecture).
- Component diagram: [diagrams.md](../architecture/diagrams.md#component--user-service-hexagon).
- Enables [CQRS-readiness](../system-design/distributed-systems.md#cqrs-readiness).
