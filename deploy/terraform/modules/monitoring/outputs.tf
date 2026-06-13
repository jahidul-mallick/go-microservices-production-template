output "sns_topic_arn" {
  description = "ARN of the SNS topic used for CloudWatch alarm notifications."
  value       = aws_sns_topic.alerts.arn
}

output "app_log_group_names" {
  description = "Map of service name to CloudWatch log group name."
  value       = { for k, v in aws_cloudwatch_log_group.app : k => v.name }
}

output "amp_workspace_id" {
  description = "Amazon Managed Prometheus workspace ID. Empty if enable_managed_prometheus = false."
  value       = var.enable_managed_prometheus ? aws_prometheus_workspace.this[0].id : ""
}

output "amp_workspace_endpoint" {
  description = "Amazon Managed Prometheus remote-write endpoint. Configure in Prometheus values."
  value       = var.enable_managed_prometheus ? aws_prometheus_workspace.this[0].prometheus_endpoint : ""
}
