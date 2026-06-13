# Kustomize Deployment (deploy/k8s/)

Alternative to Helm for teams that prefer plain YAML + overlays.

## Structure

```
deploy/k8s/
├── base/                  # Environment-agnostic manifests
│   ├── namespace.yaml
│   ├── serviceaccounts.yaml
│   ├── configmap.yaml
│   ├── secret.yaml        # Placeholders — replace with ESO or Sealed Secrets
│   ├── deployments.yaml
│   ├── services.yaml
│   ├── hpa.yaml
│   ├── pdb.yaml
│   ├── networkpolicies.yaml
│   ├── ingress.yaml
│   └── kustomization.yaml
└── overlays/
    ├── dev/               # platform-dev namespace, 1 replica, debug logging
    ├── staging/           # platform-staging namespace, 2 replicas
    └── prod/              # platform namespace, 3 replicas, strict PDB
```

## Usage

```bash
# Preview what will be applied (dry-run)
kubectl kustomize deploy/k8s/overlays/prod | kubectl apply --dry-run=client -f -

# Apply production
kubectl apply -k deploy/k8s/overlays/prod/

# Apply staging
kubectl apply -k deploy/k8s/overlays/staging/

# Apply dev
kubectl apply -k deploy/k8s/overlays/dev/
```

## Updating image tags (CI/CD)

```bash
# In the overlay directory, use kustomize edit to pin a tag
cd deploy/k8s/overlays/prod
kustomize edit set image ghcr.io/jahidul-mallick/user=ghcr.io/jahidul-mallick/user:v1.2.3
kustomize edit set image ghcr.io/jahidul-mallick/gateway=ghcr.io/jahidul-mallick/gateway:v1.2.3
git add kustomization.yaml && git commit -m "chore: promote user/gateway v1.2.3 to prod"
```

## Secrets management

Replace the placeholder Secrets in `base/secret.yaml` with:

1. **External Secrets Operator**: delete `secret.yaml` from base, add
   `ExternalSecret` CRs pointing to your secret store.
2. **Sealed Secrets**: encrypt with `kubeseal`, commit the `SealedSecret` YAML.
3. **CI injection**: generate secrets at deploy time from CI secret store
   using `kubectl create secret ... --dry-run=client -o yaml | kubectl apply -f -`.
