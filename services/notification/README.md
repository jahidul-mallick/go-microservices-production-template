# Notification Service

**Status:** placeholder (functional consumer; notification delivery stubbed).

Event-driven consumer of `user.events.v1`. Demonstrates the consumer side of the
platform's EDA: at-least-once delivery, idempotent handling (dedupe by
CloudEvents `id`), trace continuation across Kafka, and a dead-letter path for
poison messages.

## Responsibilities (target)
- Subscribe to user lifecycle events.
- Render and deliver notifications (email/SMS/push) via a provider adapter.
- Track delivery state; retry with backoff; DLQ on exhaustion.

## To productionise
- Replace the log sink with a provider adapter (SES/SendGrid/Twilio/FCM).
- Back the idempotency set with Redis/Postgres (survives restarts, multi-replica).
- Add a `user.events.v1.dlq` topic and a redrive runbook.

## Run
```bash
KAFKA_BROKERS=localhost:9092 go run ./services/notification/cmd/server
```
Ports: admin/metrics on `:9091`.
