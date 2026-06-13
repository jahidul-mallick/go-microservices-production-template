# ─────────────────────────────────────────────────────────────────────────────
# Module: monitoring
# Purpose: CloudWatch resources, SNS alerting, and optional Amazon Managed
#          Prometheus for the platform.
#
# Design decisions:
#   • CloudWatch log groups for each application service — retention configurable.
#   • Metric alarms cover the most impactful signals: CPU, connections/disk for
#     RDS; CPU/evictions for Redis; disk usage for MSK.
#   • SNS topic for alarm notifications — add email or PagerDuty subscription.
#   • Amazon Managed Prometheus is opt-in (adds cost) — use for prod long-term
#     retention and cross-cluster querying. In-cluster Prometheus is always used
#     for scraping; AMP is a remote-write target only.
# ─────────────────────────────────────────────────────────────────────────────

locals {
  name_prefix = "${var.project}-${var.environment}"

  common_tags = merge(
    {
      project     = var.project
      environment = var.environment
      owner       = var.owner
      "managed-by" = "terraform"
    },
    var.tags,
  )

  services = ["user-service", "gateway", "notification-service", "audit-service"]
}

data "aws_region" "current" {}
data "aws_caller_identity" "current" {}

# ── SNS Topic for Alerts ──────────────────────────────────────────────────────

resource "aws_sns_topic" "alerts" {
  name = "${local.name_prefix}-platform-alerts"

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-platform-alerts"
  })
}

resource "aws_sns_topic_subscription" "email" {
  count     = var.alert_email != "" ? 1 : 0
  topic_arn = aws_sns_topic.alerts.arn
  protocol  = "email"
  endpoint  = var.alert_email
}

# ── Application CloudWatch Log Groups ─────────────────────────────────────────

resource "aws_cloudwatch_log_group" "app" {
  for_each          = toset(local.services)
  name              = "/platform/${var.environment}/${each.key}"
  retention_in_days = var.app_log_retention_days

  tags = merge(local.common_tags, {
    Name    = "${local.name_prefix}-${each.key}-logs"
    service = each.key
  })
}

# ── RDS Alarms ────────────────────────────────────────────────────────────────

resource "aws_cloudwatch_metric_alarm" "rds_cpu" {
  count = var.rds_instance_id != "" ? 1 : 0

  alarm_name          = "${local.name_prefix}-rds-cpu-high"
  alarm_description   = "RDS CPU utilization exceeds ${var.rds_cpu_threshold_percent}% for 2 consecutive 5-minute periods."
  namespace           = "AWS/RDS"
  metric_name         = "CPUUtilization"
  statistic           = "Average"
  period              = 300
  evaluation_periods  = 2
  threshold           = var.rds_cpu_threshold_percent
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    DBInstanceIdentifier = var.rds_instance_id
  }

  alarm_actions             = [aws_sns_topic.alerts.arn]
  ok_actions                = [aws_sns_topic.alerts.arn]
  insufficient_data_actions = []

  tags = local.common_tags
}

resource "aws_cloudwatch_metric_alarm" "rds_connections" {
  count = var.rds_instance_id != "" ? 1 : 0

  alarm_name          = "${local.name_prefix}-rds-connections-high"
  alarm_description   = "RDS connection count exceeds ${var.rds_connections_threshold}."
  namespace           = "AWS/RDS"
  metric_name         = "DatabaseConnections"
  statistic           = "Average"
  period              = 300
  evaluation_periods  = 3
  threshold           = var.rds_connections_threshold
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    DBInstanceIdentifier = var.rds_instance_id
  }

  alarm_actions = [aws_sns_topic.alerts.arn]

  tags = local.common_tags
}

resource "aws_cloudwatch_metric_alarm" "rds_free_storage" {
  count = var.rds_instance_id != "" ? 1 : 0

  alarm_name          = "${local.name_prefix}-rds-free-storage-low"
  alarm_description   = "RDS free storage is below ${var.rds_free_storage_threshold_bytes / 1073741824} GiB."
  namespace           = "AWS/RDS"
  metric_name         = "FreeStorageSpace"
  statistic           = "Average"
  period              = 300
  evaluation_periods  = 2
  threshold           = var.rds_free_storage_threshold_bytes
  comparison_operator = "LessThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    DBInstanceIdentifier = var.rds_instance_id
  }

  alarm_actions = [aws_sns_topic.alerts.arn]

  tags = local.common_tags
}

# ── ElastiCache Alarms ────────────────────────────────────────────────────────

resource "aws_cloudwatch_metric_alarm" "redis_cpu" {
  count = var.elasticache_cluster_id != "" ? 1 : 0

  alarm_name          = "${local.name_prefix}-redis-cpu-high"
  alarm_description   = "Redis CPU utilization exceeds ${var.elasticache_cpu_threshold_percent}%."
  namespace           = "AWS/ElastiCache"
  metric_name         = "EngineCPUUtilization"
  statistic           = "Average"
  period              = 300
  evaluation_periods  = 2
  threshold           = var.elasticache_cpu_threshold_percent
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    ReplicationGroupId = var.elasticache_cluster_id
  }

  alarm_actions = [aws_sns_topic.alerts.arn]

  tags = local.common_tags
}

resource "aws_cloudwatch_metric_alarm" "redis_evictions" {
  count = var.elasticache_cluster_id != "" ? 1 : 0

  alarm_name          = "${local.name_prefix}-redis-evictions-high"
  alarm_description   = "Redis evictions exceed ${var.elasticache_evictions_threshold} per 5 minutes — consider increasing memory or TTLs."
  namespace           = "AWS/ElastiCache"
  metric_name         = "Evictions"
  statistic           = "Sum"
  period              = 300
  evaluation_periods  = 2
  threshold           = var.elasticache_evictions_threshold
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    ReplicationGroupId = var.elasticache_cluster_id
  }

  alarm_actions = [aws_sns_topic.alerts.arn]

  tags = local.common_tags
}

# ── MSK Alarms ────────────────────────────────────────────────────────────────

resource "aws_cloudwatch_metric_alarm" "msk_disk" {
  count = var.msk_cluster_name != "" ? 1 : 0

  alarm_name          = "${local.name_prefix}-msk-disk-high"
  alarm_description   = "MSK broker disk usage exceeds ${var.msk_disk_used_threshold_percent}%."
  namespace           = "AWS/Kafka"
  metric_name         = "KafkaDataLogsDiskUsed"
  statistic           = "Average"
  period              = 300
  evaluation_periods  = 3
  threshold           = var.msk_disk_used_threshold_percent
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    "Cluster Name" = var.msk_cluster_name
  }

  alarm_actions = [aws_sns_topic.alerts.arn]

  tags = local.common_tags
}

# ── Amazon Managed Prometheus (optional) ──────────────────────────────────────

resource "aws_prometheus_workspace" "this" {
  count = var.enable_managed_prometheus ? 1 : 0
  alias = "${local.name_prefix}-amp"

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-amp"
  })
}
