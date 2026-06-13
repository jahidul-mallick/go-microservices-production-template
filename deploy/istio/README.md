# Istio Configuration (deploy/istio/)

This directory contains Istio service mesh configuration for the platform
namespace.  It assumes Istio is installed with the `demo` or `default` profile
and that the `platform` namespace has the `istio-injection: enabled` label.

## Files

| File | Purpose |
|------|---------|
| `peer-authentication.yaml` | STRICT mTLS for the entire mesh and the platform namespace |
| `gateway.yaml` | Istio Gateway — TLS termination for `api.platform.example` |
| `virtualservice.yaml` | Traffic routing: canary header + weighted split for user-service |
| `destinationrule.yaml` | Subsets (v1/v2), connection pool limits, outlier detection (circuit breaker) |
| `authorization-policy.yaml` | L7 RBAC: deny-all + explicit allow rules per service |
| `sidecar.yaml` | Limit xDS scope to platform + istio-system (reduces Envoy memory) |
| `telemetry.yaml` | Access logs + OTLP tracing at 5% sampling |

## Apply order

Apply in this order (CRDs must exist before CRs):

```bash
# 1. mTLS first — no traffic until mesh is ready anyway
kubectl apply -f deploy/istio/peer-authentication.yaml

# 2. Gateway + routing
kubectl apply -f deploy/istio/gateway.yaml
kubectl apply -f deploy/istio/destinationrule.yaml
kubectl apply -f deploy/istio/virtualservice.yaml

# 3. Authorization (apply after services are running to avoid lockout)
kubectl apply -f deploy/istio/authorization-policy.yaml

# 4. Sidecar scope + telemetry
kubectl apply -f deploy/istio/sidecar.yaml
kubectl apply -f deploy/istio/telemetry.yaml

# Or apply all at once (works if services are already running):
kubectl apply -f deploy/istio/
```

## Verify mTLS

```bash
# Check PeerAuthentication modes across all namespaces
kubectl get peerauthentication -A

# Verify mTLS is active between two pods (look for "mTLS" in the connection)
kubectl exec -n platform <gateway-pod> -c istio-proxy -- \
  curl -sS http://user-service:8080/api/v1/users \
  -w "\nTLS: %{ssl_verify_result}\n"

# Use Kiali to visualise traffic security:
# Dashboard → Graph → Security (lock icons should show green locks)

# Check istiod mTLS status
istioctl authn tls-check -n platform <gateway-pod> user-service.platform.svc.cluster.local
```

## Canary promotion steps (user-service v1 → v2)

1. **Deploy v2 Deployment** alongside v1 (different version label):
   ```bash
   # Deploy with version=0.2.0 label on the pod template
   kubectl apply -f deploy/k8s/base/deployments-v2.yaml  # separate manifest
   ```

2. **Test with header routing** (zero user impact):
   ```bash
   curl -H "x-canary: true" https://api.platform.example/api/v1/users
   ```
   Monitor error rates for v2 in Grafana (filter by `destination_version="0.2.0"`).

3. **Gradually increase weight**:
   Edit `virtualservice.yaml`, change the weighted-canary-route:
   ```yaml
   - destination: {subset: v1}
     weight: 80
   - destination: {subset: v2}
     weight: 20
   ```
   Apply and monitor for 15 minutes.  Continue: 50/50 → 20/80 → 0/100.

4. **Complete promotion**:
   ```yaml
   - destination: {subset: v2}
     weight: 100
   ```
   Update the DestinationRule `v1` subset label to the new tag.
   Delete the old v1 Deployment.

5. **Update subsets** in `destinationrule.yaml`: move `v1` label to the new
   image tag, remove the old Deployment.

## Blue-green recipe (instant cut-over)

Blue-green is a special case of canary where you switch 100% at once.

1. **Deploy "green" Deployment** with `version: green` label:
   ```yaml
   # In the Deployment pod template labels:
   version: "green"
   ```

2. **Verify green** using the header canary (set `x-canary: true` → green):
   Temporarily add a header-match route in `virtualservice.yaml`:
   ```yaml
   - match:
       - headers:
           x-env: {exact: "green"}
     route:
       - destination: {host: user-service, subset: green}
   ```

3. **Cut over**: edit `virtualservice.yaml` to send 100% to `green`:
   ```yaml
   - name: default
     route:
       - destination: {subset: green}
         weight: 100
   ```

4. **Keep blue running** for instant rollback window (15–30 minutes).
   To roll back: switch the VirtualService weight back to blue.

5. **Delete blue** after confidence period:
   ```bash
   kubectl delete deployment user-service-blue -n platform
   ```

The key advantage of blue-green over rolling update: the switch is
instantaneous (no partial state) and rollback takes ~5 seconds (VirtualService
update applies within seconds via xDS push).
