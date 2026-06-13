# Runbook: Deploy Rollback

**Trigger:** post-deploy regression (errors/latency up, alerts firing after a release) · **Severity:** matches the regression · [Runbook index](README.md)

## Alert / Symptom

Shortly after a deploy, an SLO alert fires (`HighErrorRate`, `HighLatencyP99`, `TargetDown`) or a behavioral regression is reported. The deploy annotation in Grafana lines up with the start of the problem.

## Impact

A bad release is actively degrading the service. The fastest safe action is almost always to **return to the last known-good version**, then diagnose offline. Rolling forward with an untested fix during an incident risks compounding the damage.

## Dashboards & Queries

- Grafana: overlay the deploy/version annotation on the RED and SLO dashboards; confirm the regression starts at the rollout.
- Version in flight:
  ```promql
  count by (version) (up{job="user-service"})
  ```
  (the `version` label comes from `pkg/version`, set via build `LDFLAGS`).
- Per-route errors/latency to confirm scope (see [high-error-rate](high-error-rate.md) / [high-latency](high-latency.md)).

## Diagnosis

1. **Confirm causation:** does the regression coincide with the rollout? If a canary is in play, is the bad behavior isolated to the canary subset (Istio weighted routing)?
2. **Scope:** one route or service-wide? One version or mixed (rollout half-done)?
3. **Is it data/migration-related?** If the deploy included a DB migration, a plain rollback of the binary may be insufficient or unsafe — see "Migrations" below.

## Mitigation / Remediation

**Canary in progress** → set traffic weight back to 100% stable (Istio `VirtualService`), halting the canary. No pod rollback needed.

**Full rollout (Kustomize/Helm):**
```bash
# Kubernetes-native
kubectl rollout undo deployment/<svc> -n platform
kubectl rollout status deployment/<svc> -n platform

# Helm
helm rollback <release> <previous-revision> -n platform
```

**Verify recovery:** `job:http_error_ratio:rate5m` and `job:http_latency_p99:rate5m` return to baseline; the firing alert clears; `/readyz` healthy.

### Migrations (important)

Migrations are designed to be **backward-compatible / expand-contract** so the previous binary still runs against the new schema. If a release coupled a non-backward-compatible migration with code:
- Prefer rolling back the **code** only; if the new schema is compatible (additive), the old code keeps working.
- Only run `server migrate down` / `make migrate-down` if the migration is genuinely reversible and you've confirmed no data depends on it. Destructive down-migrations during an incident need the database owner's sign-off ([database-failover](database-failover.md) for restore options).

## Rollback (of the rollback)

If the previous version is *also* unhealthy (e.g. the real cause is a dependency, not the code), stop rolling versions and pivot to dependency diagnosis ([high-error-rate](high-error-rate.md), [database-failover](database-failover.md)).

## Escalation

- Rollback doesn't restore health → the deploy wasn't the cause; escalate to platform on-call and widen diagnosis.
- Migration rollback required and risky → page database owner before any destructive `down`.
- After recovery: open a follow-up to add the missing test/guard that let the regression ship (and an [ADR](../adr/) if it reveals a design gap).
