# Module: monitoring

CloudWatch log groups, metric alarms, SNS alert topic, and optional Amazon Managed Prometheus for the platform.

## What it creates

| Resource | Notes |
|---|---|
| SNS Topic | `<project>-<env>-platform-alerts` — subscribe email/PagerDuty |
| CloudWatch Log Groups | One per service (user, gateway, notification, audit) |
| RDS Alarms | CPU > 80%, connections > 100, free storage < 5 GiB |
| ElastiCache Alarms | CPU > 80%, evictions > 100/period |
| MSK Alarms | Disk used > 80% |
| AMP Workspace | Optional; remote-write target for in-cluster Prometheus |

## Observability architecture

```
Pods → stdout/stderr → Fluent Bit → CloudWatch Logs (this module)
Pods → /metrics     → Prometheus (in-cluster) ──────────────────→ Grafana
                                               ─(optional)──────→ AMP Workspace
```

## Amazon Managed Prometheus

Enable with `enable_managed_prometheus = true`. Cost: ~$0.90/million samples ingested + $0.03/GB queried.

Configure Prometheus remote-write:

```yaml
remoteWrite:
  - url: <amp_workspace_endpoint>api/v1/remote_write
    sigv4:
      region: us-east-1
    queueConfig:
      maxSamplesPerSend: 1000
      maxShards: 200
      capacity: 2500
```

The Prometheus pod needs an IRSA role with `aps:RemoteWrite` permission. Add this to the `iam` module's `app_irsa_configs`.

## Adding PagerDuty

Add an HTTPS subscription to the SNS topic:

```hcl
resource "aws_sns_topic_subscription" "pagerduty" {
  topic_arn              = module.monitoring.sns_topic_arn
  protocol               = "https"
  endpoint               = "https://events.pagerduty.com/integration/xxx/enqueue"
  endpoint_auto_confirms = true
}
```

## Usage

```hcl
module "monitoring" {
  source = "../../modules/monitoring"

  project     = "goplatform"
  environment = "prod"
  alert_email = "platform-oncall@example.com"

  rds_instance_id        = module.rds.db_instance_id
  elasticache_cluster_id = module.elasticache.replication_group_id
  msk_cluster_name       = module.msk.cluster_name

  enable_managed_prometheus = true
}
```
