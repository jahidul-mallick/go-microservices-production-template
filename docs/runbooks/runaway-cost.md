# Runbook: Runaway Cost

**Alert:** cost/budget anomaly (AWS Budgets / Cost Anomaly Detection) · **Severity:** Sev2/Sev3 · [Runbook index](README.md)

## Alert / Symptom

Cloud spend is rising abnormally: a budget threshold breached, a Cost Anomaly Detection alert, or an unexpected jump in daily run-rate. Not a user-facing outage, but a financial incident that can also indicate a misconfiguration or abuse.

## Impact

Budget overrun. Sometimes a leading indicator of a real problem: a retry storm, runaway autoscaling, a hot loop driving traffic, log/trace volume explosion, or an external abuse/DDoS pattern.

## Dashboards & Queries

- **AWS:** Cost Explorer (group by service + tag), Cost Anomaly Detection, the Budgets dashboard.
- **Kubernetes:** node count and pod count over time; HPA replica counts:
  ```promql
  sum(kube_deployment_spec_replicas) by (deployment)
  count(kube_node_info)
  ```
- **Traffic:** `sum(rate(http_server_requests_total[5m]))` — is request volume itself abnormal?
- **Telemetry volume:** Loki ingestion rate, Prometheus series count, trace sampling ratio (`OTEL_TRACES_SAMPLER_RATIO`).

## Diagnosis

Walk the usual cost drivers, biggest first:

1. **Compute (EKS nodes):** did HPA/Cluster Autoscaler scale way up? Driven by real traffic, a retry storm, or a runaway CPU bug? Check replica trends vs request rate.
2. **Data transfer:** cross-AZ / cross-region traffic (chatty services across AZs, MirrorMaker, replica traffic). Cross-region egress is expensive.
3. **Managed data services:** an oversized RDS/ElastiCache/MSK instance class, a new read replica, or storage/IOPS growth (e.g. outbox table never pruned).
4. **Observability:** trace sampling left at `1.0` in prod, exploding log/metric cardinality (high-cardinality labels), or Loki/Prometheus retention too long.
5. **Abuse/traffic:** an external spike (scrapers, DDoS) inflating both compute and egress — cross-check with the gateway rate-limit rejections.
6. **Orphaned resources:** leftover dev/staging stacks, unattached volumes, idle load balancers.

## Mitigation / Remediation

- **Runaway autoscaling** → set/tighten HPA `maxReplicas` and node-group ceilings; fix the underlying driver (retry storm, hot loop). Confirm Istio retries are bounded.
- **Telemetry over-spend** → lower `OTEL_TRACES_SAMPLER_RATIO` (e.g. 0.05 in prod), drop high-cardinality labels, shorten retention. See [ADR-0004](../adr/0004-observability-stack.md).
- **Oversized data services** → right-size instance classes in Terraform; prune the outbox table ([outbox-backlog](outbox-backlog.md)); review storage/IOPS.
- **Cross-AZ/region transfer** → pin chatty traffic to a zone where possible; review MirrorMaker scope.
- **Abuse** → tighten edge rate limits, add WAF rules, block offending sources.
- **Orphans** → `terraform plan` to find drift; destroy unused environments.

## Rollback

If a recent IaC change (`terraform apply`) caused the spike (e.g. an upsized instance or extra replica), revert the Terraform change and re-apply, or roll back the offending Helm/Kustomize value.

## Escalation

- Spend anomaly that's actually a **security event** (DDoS/abuse) → escalate to security on-call.
- Sustained overrun with no clear cause → involve the platform owner and finance/cost owner; set a hard budget action (alert → throttle → cap) to bound exposure.
