# Runbook: Service Down

**Alert:** `TargetDown` · **Severity:** Sev1 (public path) / Sev2 (consumer) · [Runbook index](README.md)

## Alert / Symptom

Prometheus cannot scrape a service's `/metrics` target, or Kubernetes readiness/liveness probes are failing. One or more replicas of `gateway`, `user-service`, `notification`, or `audit` have no healthy endpoints. Symptoms: 502/503 at the edge, `up == 0` in Prometheus, pods in `CrashLoopBackOff`/`NotReady`.

## Impact

- `gateway` down → **total outage** of the public API.
- `user-service` down → reads/writes fail (gateway returns 5xx); events stop being produced.
- `notification`/`audit` down → no immediate user impact, but event processing stalls and consumer lag grows (see [kafka-consumer-lag](kafka-consumer-lag.md)).

## Dashboards & Queries

- Grafana: "Service Overview (RED)" — look for the dropped service.
- Prometheus:
  ```promql
  up{job=~"gateway|user-service|notification|audit"} == 0
  kube_pod_status_phase{phase!="Running"}
  ```
- Probe endpoints (admin port `:9091`): `/livez`, `/readyz`, `/startupz`.

## Diagnosis

1. `kubectl get pods -n platform -o wide` — identify crashing/NotReady pods and which node.
2. `kubectl describe pod <pod> -n platform` — check events: image pull errors, OOMKilled, failed probes, scheduling failures.
3. `kubectl logs <pod> -n platform --previous` — last crash reason. JSON logs include `trace_id` and the failing dependency.
4. Distinguish causes:
   - **Crash on startup** → bad config/secret, failed DB connect, failed migration (user-service runs migrations if `AUTO_MIGRATE`).
   - **Readiness failing** → a dependency is down (Postgres/Redis/Kafka). Check `/readyz` body, which reflects dependency health.
   - **OOMKilled** → memory limit too low or a leak; check `container_memory_working_set_bytes`.
   - **All pods down at once** → shared dependency (DB/Kafka) or a bad deploy.

## Mitigation / Remediation

- **Bad deploy** → roll back (see [deploy-rollback](deploy-rollback.md)).
- **Dependency down** → fix the dependency:
  - Postgres → [database-failover](database-failover.md).
  - Kafka/Redis → check the managed service (MSK/ElastiCache) status; restart consumers once healthy.
- **OOMKilled** → raise memory limits in the Helm values / overlay and redeploy; investigate the leak.
- **Bad config/secret** → correct the ConfigMap/Secret (External Secrets), `kubectl rollout restart deployment/<svc>`.
- **Capacity** → if scheduling failed (insufficient nodes), scale the node group / let Cluster Autoscaler add nodes.

## Rollback

If the incident began with a release: `kubectl rollout undo deployment/<svc> -n platform` (or Helm/Kustomize revert) and confirm `/readyz` recovers. See [deploy-rollback](deploy-rollback.md).

## Escalation

- Public outage (gateway/user-service) unresolved in **15 min** → escalate to platform on-call lead; declare Sev1.
- Suspected data-store failure → page the database owner and follow [database-failover](database-failover.md).
- Cloud/infra (EKS control plane, node group) → involve the infrastructure owner.
