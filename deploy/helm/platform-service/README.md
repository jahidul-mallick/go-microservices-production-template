# platform-service Helm Chart

Reusable chart for all four platform Go microservices.  A single chart template
set is parameterized by per-service values files.

## Prerequisites

- Helm >= 3.10
- Kubernetes >= 1.25
- Istio >= 1.17 (for mTLS and traffic management)
- Prometheus Operator / kube-prometheus-stack (for ServiceMonitor)
- NGINX Ingress Controller (for api-gateway ingress)

## Install a single service

```bash
# Production user-service
helm upgrade --install user deploy/helm/platform-service \
  -f deploy/helm/platform-service/values-user.yaml \
  -f deploy/helm/platform-service/values-prod.yaml \
  -n platform --create-namespace

# Production api-gateway
helm upgrade --install gateway deploy/helm/platform-service \
  -f deploy/helm/platform-service/values-gateway.yaml \
  -f deploy/helm/platform-service/values-prod.yaml \
  -n platform

# Staging notification-service
helm upgrade --install notification deploy/helm/platform-service \
  -f deploy/helm/platform-service/values-notification.yaml \
  -f deploy/helm/platform-service/values-staging.yaml \
  -n platform

# Dev audit-service
helm upgrade --install audit deploy/helm/platform-service \
  -f deploy/helm/platform-service/values-audit.yaml \
  -f deploy/helm/platform-service/values-dev.yaml \
  -n platform
```

## Override image tag at deploy time

```bash
helm upgrade --install user deploy/helm/platform-service \
  -f values-user.yaml -f values-prod.yaml \
  --set image.tag=v1.2.3 \
  -n platform
```

## Values layering order

```
values.yaml          (chart defaults)
  + values-<service>.yaml   (service-specific ports, env, resources)
    + values-<env>.yaml     (replica counts, HPA bounds, log level)
      + --set ...           (CI-injected secrets, image tags)
```

## Secrets management

Never commit real secrets.  Use one of:

1. **External Secrets Operator** — create an `ExternalSecret` CR pointing to
   AWS SSM / GCP Secret Manager / Vault.  The ESO reconciles the k8s Secret.
2. **helm-secrets plugin** — encrypt `secrets.enc.yaml` with SOPS/age and pass
   `-f secrets.enc.yaml` to helm.
3. **CI injection** — pass `--set secretEnv.POSTGRES_DSN=$DSN` from CI, where
   `$DSN` is pulled from the CI secrets store.

## Linting

```bash
helm lint deploy/helm/platform-service -f values-user.yaml -f values-prod.yaml
helm template user deploy/helm/platform-service \
  -f values-user.yaml -f values-prod.yaml | kubectl apply --dry-run=client -f -
```
