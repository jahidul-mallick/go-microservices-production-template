# platform — Umbrella Helm Chart

Installs all four platform microservices in a single `helm upgrade --install`
command by aggregating the `platform-service` sub-chart four times with
different aliases and values.

## Prerequisites

Same as `platform-service` chart (Helm 3.10+, k8s 1.25+, Istio, Prometheus
Operator, NGINX Ingress Controller).

## One-command install (full platform)

```bash
# 1. Pull sub-chart dependencies (resolves file:// references)
helm dependency update deploy/helm/platform

# 2. Install / upgrade the entire platform into the platform namespace
helm upgrade --install platform deploy/helm/platform \
  --namespace platform \
  --create-namespace \
  --wait \
  --timeout 10m

# 3. Override image tags for a coordinated release
helm upgrade --install platform deploy/helm/platform \
  --namespace platform \
  --set user.image.tag=v1.2.3 \
  --set gateway.image.tag=v1.2.3 \
  --set notification.image.tag=v1.2.3 \
  --set audit.image.tag=v1.2.3
```

## Environment-specific install

```bash
# Staging
helm upgrade --install platform deploy/helm/platform \
  --namespace platform \
  -f deploy/helm/platform-service/values-staging.yaml

# Production (inject secrets from CI)
helm upgrade --install platform deploy/helm/platform \
  --namespace platform \
  --set user.secretEnv.POSTGRES_DSN="$POSTGRES_DSN" \
  --set user.secretEnv.JWT_SIGNING_KEY="$JWT_KEY" \
  --set gateway.secretEnv.JWT_SIGNING_KEY="$JWT_KEY"
```

## Per-service upgrade (preferred in production)

For production, prefer upgrading individual services to limit blast radius:

```bash
helm upgrade --install user deploy/helm/platform-service \
  -f deploy/helm/platform-service/values-user.yaml \
  -f deploy/helm/platform-service/values-prod.yaml \
  --set image.tag=v1.2.4 \
  -n platform
```

## Rollback

```bash
# Rollback the entire platform umbrella
helm rollback platform 1 -n platform

# Rollback a single service
helm rollback user 2 -n platform
```

## Dependency graph

```
platform (umbrella)
├── user      → platform-service (alias: user)
├── gateway   → platform-service (alias: gateway)
├── notification → platform-service (alias: notification)
└── audit     → platform-service (alias: audit)
```
