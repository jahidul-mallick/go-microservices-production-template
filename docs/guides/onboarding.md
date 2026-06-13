# Developer Onboarding — Day 1

> Get from zero to a running stack, a passing test suite, and your first change. Budget ~30–60 minutes.

- [Prerequisites](#prerequisites)
- [Clone & Bring Up the Stack](#clone--bring-up-the-stack)
- [Run a Service Locally](#run-a-service-locally)
- [Run the Tests](#run-the-tests)
- [Code Tour — Where Things Live](#code-tour--where-things-live)
- [How To: Add an Endpoint](#how-to-add-an-endpoint)
- [How To: Add a Field](#how-to-add-a-field)
- [How To: Add a Migration](#how-to-add-a-migration)
- [PR Workflow](#pr-workflow)
- [ADR Expectations](#adr-expectations)

## Prerequisites

- **Go 1.25+** (`go version`)
- **Docker + Docker Compose** (the local stack runs in containers)
- **make**, **curl**, **jq**
- Optional: **buf** (regenerate proto), **k6** (load tests), **golangci-lint** (runs via `go run` in the Makefile)

Run `make help` to see every target.

## Clone & Bring Up the Stack

```bash
git clone https://github.com/jahidul-mallick/go-microservices-production-template.git
cd go-microservices-production-template
cp .env.example .env          # dev-friendly defaults; .env is git-ignored
make up                       # builds images, starts datastores + observability + all 4 services
make logs                     # tail everything
```

UIs: Gateway `:8000`, user REST `:8080`, Grafana `:3000` (admin/admin), Prometheus `:9090`, Jaeger `:16686`. Then run the [end-to-end walkthrough in the README](../../README.md#end-to-end-walkthrough) to create a user and watch the trace, metrics, logs, and event fan-out.

Tear down: `make down` (keep data) or `make nuke` (delete volumes).

## Run a Service Locally

You can run a single service against the compose-managed datastores (config comes from the environment / `.env`):

```bash
make run-user                 # go run ./services/user/cmd/server
# gateway needs to know where the user-service is:
USER_SERVICE_URL=http://localhost:8080 go run ./services/gateway/cmd/server
```

The user-service binary also runs migrations:

```bash
make migrate-up               # server migrate up   (uses POSTGRES_DSN)
make migrate-down             # server migrate down
```

Set `AUTO_MIGRATE=true` to apply migrations automatically on startup (handy in dev).

## Run the Tests

```bash
make test                     # unit tests, -race, atomic coverage → coverage.out
make cover                    # open the HTML coverage report
make test-integration         # integration tests (-tags=integration; needs Docker / testcontainers)
make lint vet                 # static analysis
make vuln                     # govulncheck
make ci                       # exactly what CI runs: tidy vet lint test
```

The domain and application layers are unit-testable with **no infrastructure** (`services/user/internal/domain/user_test.go`, `internal/app/service_test.go`) — that's the payoff of the [hexagonal design](../adr/0001-hexagonal-architecture.md). Adapter tests (e.g. `repository_integration_test.go`) use testcontainers and the `integration` build tag.

## Code Tour — Where Things Live

| You want to change… | Go here |
| --- | --- |
| Business rules / invariants | `services/user/internal/domain/` (aggregate, value objects, events, ports) |
| Use cases / orchestration | `services/user/internal/app/service.go` |
| REST API shape | `services/user/internal/adapter/inbound/http/{router,handler}.go` |
| gRPC API | `services/user/internal/adapter/inbound/grpc/server.go` + `api/proto/` |
| DB persistence / outbox | `services/user/internal/adapter/outbound/postgres/` |
| Caching | `services/user/internal/adapter/outbound/rediscache/cache.go` |
| Event publishing | `services/user/internal/adapter/outbound/kafka/publisher.go` |
| Wiring (composition root) | `services/user/internal/bootstrap/app.go`, `cmd/server/` |
| Config / env vars | `services/user/internal/config/config.go`, `.env.example` |
| Shared middleware/server | `pkg/httpx`, `pkg/grpcx` |
| Auth / RBAC | `pkg/auth`, route guards in the http router |
| Cross-cutting libs | `pkg/{config,log,telemetry,errors,health,postgres,redis,kafka,run,version}` |
| Deploy | `deploy/{docker,helm,k8s,istio,terraform}` |
| Observability config | `observability/` |

The `gateway`, `notification`, and `audit` services are intentionally thinner (they don't carry domain complexity) and live under `services/<name>/cmd/server`.

## How To: Add an Endpoint

Following the dependency-inward rule:

1. **Domain/app first.** If it's new behavior, add the use case to `app/service.go` and any domain method/invariant in `domain/`. Keep infra out of the domain.
2. **Port (if needed).** If the use case needs a new capability from infrastructure, add a method to the relevant port interface in `domain/ports.go`, then implement it in the outbound adapter(s).
3. **Inbound adapter.** Add the route in `adapter/inbound/http/router.go` with the correct RBAC guard (`requirePerm(cfg, PermRead|PermWrite)`), and the handler in `handler.go` (map DTO ↔ app command, translate errors via `httpx.Error`).
4. **gRPC parity (if applicable).** Add the RPC to `api/proto/platform/user/v1/user.proto`, run `make proto`, implement it in the gRPC server.
5. **Tests.** Unit-test the use case; add an HTTP/gRPC test for the adapter.

## How To: Add a Field

Example: add a `phone` field to `User`.

1. **Domain:** add the field + validation to `domain/user.go` (and an invariant if needed).
2. **Migration:** add a new pair of SQL files (see below) to add the column.
3. **Repository:** include the column in the insert/select mapping in `postgres/repository.go`.
4. **Cache projection:** include it in the Redis projection (`rediscache/cache.go`) — but **never** cache secrets (the password hash is deliberately omitted).
5. **DTOs:** add it to the request/response structs in `http/handler.go` and the proto message; regen with `make proto`.
6. **Event payload:** if downstream consumers need it, include it in the event payload so `notification`/`audit` can use it.

## How To: Add a Migration

Migrations are embedded SQL in `services/user/migrations/` (`embed.go` embeds them) and applied by the built-in runner. Naming: `NNNN_description.up.sql` / `NNNN_description.down.sql` (sequential, zero-padded).

```bash
# create the next pair, e.g. 0003_add_phone.up.sql / .down.sql
make migrate-up        # apply
make migrate-down      # roll back the last one
```

Guidelines:
- **Backward-compatible / expand-contract:** add columns as nullable or with defaults so the *previous* binary still runs against the new schema (enables zero-downtime deploys and safe rollback — see [deploy-rollback](../runbooks/deploy-rollback.md)).
- Always write a working `.down.sql`.
- Add indexes thoughtfully (the `users` table already has a unique email index and a keyset-pagination composite index).

## PR Workflow

1. Branch off `main` (don't commit to `main`).
2. Keep changes focused; respect the layer boundaries (no infra imports in `domain`).
3. Run `make ci` locally before pushing (`tidy vet lint test`); add tests for new behavior.
4. Open a PR. CI (`.github/workflows/ci.yml`) runs the quality gate; `security.yml` runs scans.
5. Address review; squash-or-merge per repo convention. See [CONTRIBUTING.md](../../CONTRIBUTING.md) and `CODEOWNERS`.

## ADR Expectations

If your change is a **load-bearing decision** — a new technology, a cross-cutting pattern, a tradeoff future maintainers will question — record it as an [ADR](../adr/). Copy [`0000-template.md`](../adr/0000-template.md) to the next number, fill in Context / Decision / Consequences / Alternatives, and link it from the [ADR index](../adr/) and (if relevant) the [HLD](../system-design/hld.md). Routine changes (a field, a bug fix, an endpoint that follows existing patterns) do **not** need an ADR.
