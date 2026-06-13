# API Gateway

The single, hardened entry point to the platform. Sits behind NGINX Ingress +
Istio in production.

## Responsibilities
- **Routing**: reverse-proxies `/api/v1/users/*` to the user-service. Add gRPC
  or gRPC-transcoded backends the same way.
- **Edge middleware**: correlation IDs, structured logs, metrics, recovery,
  security headers, per-client rate limiting.
- **AuthN at the edge**: validates JWTs (defense in depth with the services).
- **Dev token endpoint** (`POST /auth/token`, non-prod only): mints a demo JWT
  so the stack is runnable without an external IdP.

## Endpoints
| Method | Path                  | Notes                          |
| ------ | --------------------- | ------------------------------ |
| POST   | `/auth/token`         | dev only; returns a Bearer JWT |
| *      | `/api/v1/users/*`     | proxied to user-service        |
| GET    | `:9091/livez,/readyz,/metrics` | admin port             |

## Run
```bash
USER_SERVICE_URL=http://localhost:8080 go run ./services/gateway/cmd/server
# default edge port :8000
```
