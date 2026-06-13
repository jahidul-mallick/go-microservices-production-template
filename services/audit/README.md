# Audit Service

**Status:** placeholder (functional consumer; sink is structured logs).

Append-only consumer of `user.events.v1` that records an immutable audit entry
for every user domain event. Uses a **separate consumer group** from
Notification, so both receive every event independently (log fan-out, not a
queue).

## Responsibilities (target)
- Capture who/what/when for every state-changing event (compliance, forensics).
- Write to an append-only / WORM store (e.g. partitioned Postgres, S3 Object
  Lock, or a dedicated audit log pipeline).
- Expose query APIs for investigations (out of scope for the template).

## To productionise
- Replace the structured-log sink with an append-only store.
- Add tamper-evidence (hash chaining) and retention policies.

## Run
```bash
KAFKA_BROKERS=localhost:9092 go run ./services/audit/cmd/server
```
Ports: admin/metrics on `:9091`.
