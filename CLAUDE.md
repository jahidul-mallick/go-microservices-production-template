# CLAUDE.md

Guidance for AI assistants (and humans) working in this repository.

## What this is

A production-grade **Go microservices platform template** / reference
architecture. One fully-implemented service (**user-service**) demonstrates the
patterns; the others (**gateway**, **notification**, **audit**) show the edge
and event-driven consumer roles. Everything around it — Docker, Helm, Kustomize,
Istio, Terraform (AWS/EKS), CI/CD, full observability, and extensive docs — is
production-shaped.

## Golden rules

- **Single Go module**: `github.com/jahidul-mallick/go-microservices-production-template`
  (note the hyphen in the owner). Go 1.25. One `go.mod` at the root.
- **Hexagonal/clean + DDD**: in `services/*/internal`, dependencies point inward.
  `domain` imports **no** infrastructure (only `pkg/errors`, which is
  transport-agnostic). Adapters depend on the app/domain, never the reverse.
- **Shared platform code lives in `pkg/`** and must stay transport/infra-neutral
  where it claims to be (e.g. `pkg/errors` knows nothing about HTTP/gRPC; the
  mapping lives in `pkg/httpx` and `pkg/grpcx`).
- **Every service** exposes operational endpoints on the **admin port `9091`**:
  `/livez`, `/readyz`, `/startupz`, `/metrics`, `/version`, `/debug/pprof/*`.
  Probes target 9091, never the public port.
- **Config is environment variables** only (12-factor). See `.env.example`.
- **Events** are CloudEvents v1.0 JSON on Kafka topic `user.events.v1`, written
  via the **transactional outbox** (same DB tx as the state change) and shipped
  by a relay. Consumers must be **idempotent** (at-least-once delivery).

## Layout

```
api/            buf v2 protobuf workspace; generated Go in api/gen/go
pkg/            shared libs: config log telemetry errors httpx grpcx auth
                health postgres redis kafka run version
services/
  user/         FULL reference service (hexagonal): cmd, internal/{domain,app,
                adapter/{inbound/{http,grpc},outbound/{postgres,rediscache,kafka,
                security}},config,bootstrap}, migrations (embedded SQL)
  gateway/      edge reverse-proxy + JWT validation + dev token endpoint
  notification/ Kafka consumer (notifications) — placeholder but functional
  audit/        Kafka consumer (audit log) — placeholder but functional
deploy/         docker/ helm/ k8s/ istio/ terraform/
observability/  otel-collector prometheus loki promtail grafana slo
docs/           system-design, architecture (Mermaid), adr, runbooks, guides, security
test/load/      k6 load/perf scripts
```

## Common commands

```bash
make help            # list everything
make ci              # tidy + vet + lint + test (what PR CI runs)
make test            # unit tests (-race -short) + coverage
make test-integration# integration tests (-tags=integration; needs Postgres via POSTGRES_TEST_DSN)
make run-user        # run user-service locally (reads .env if present)
make up / down / nuke# full local stack via docker compose
make proto           # regenerate gRPC from api/proto (needs buf + plugins)
make build           # build all service binaries to ./bin
make docker-build    # build all images from deploy/docker/Dockerfile
```

> The `-race` flag needs cgo (a C toolchain). On a bare Windows box without gcc,
> run `go test -short ./...` (no `-race`); CI runs `-race` on Linux.

## Conventions that matter when editing

- **Errors**: construct typed errors with `pkg/errors` (`errors.NotFound(...)`,
  `errors.Invalid(...)`, etc.). Inbound adapters translate `Code` → HTTP status
  (`pkg/httpx`) / gRPC code (`pkg/grpcx`). Internal (5xx) errors are sanitized
  before reaching clients.
- **Logging**: `slog` only, via `pkg/log`. The logger rides on `context`; use
  `log.FromContext(ctx)`. `trace_id`/`span_id` are injected automatically.
  Never log secrets/PII (passwords, hashes, tokens).
- **Context first**: every I/O function takes `context.Context` as its first arg.
- **New service**: copy the shape of an existing `cmd/server/main.go` (load
  config → logger → telemetry → build → `run.Run`), expose the admin mux on
  9091, register readiness checks for each hard dependency, and add it to
  `deploy/`.
- **Ports**: user HTTP 8080 / gRPC 9090; gateway 8000; admin 9091 everywhere.
- **Adding a proto change**: edit `api/proto/...`, run `make proto`, commit the
  regenerated `api/gen/go`. `make proto-lint` enforces hygiene; CI runs
  `buf breaking`.
- **Architecture changes** (a new boundary, dependency, or operational
  contract) require an ADR in `docs/adr/`.

## Verifying changes

Run `go build ./... && go vet ./... && go test -short ./...` before claiming a
change works. The whole module compiles and tests pass today — keep it that way.
