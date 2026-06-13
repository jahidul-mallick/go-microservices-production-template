output "vpc_id" {
  description = "Production VPC ID."
  value       = module.vpc.vpc_id
}

output "cluster_name" {
  description = "Production EKS cluster name."
  value       = module.eks.cluster_name
}

output "cluster_endpoint" {
  description = "EKS API server endpoint."
  value       = module.eks.cluster_endpoint
}

output "kubeconfig_command" {
  description = "Command to configure kubectl."
  value       = module.eks.kubeconfig_command
}

output "rds_endpoint" {
  description = "RDS PostgreSQL endpoint."
  value       = module.rds.db_endpoint
}

output "rds_secret_arn" {
  description = "Secrets Manager ARN for RDS credentials."
  value       = module.rds.secret_arn
}

output "redis_primary_endpoint" {
  description = "Redis primary endpoint."
  value       = module.elasticache.primary_endpoint
}

output "redis_reader_endpoint" {
  description = "Redis reader endpoint (load-balanced)."
  value       = module.elasticache.reader_endpoint
}

output "redis_secret_arn" {
  description = "Secrets Manager ARN for Redis auth token."
  value       = module.elasticache.secret_arn
}

output "kafka_bootstrap_tls" {
  description = "MSK bootstrap brokers (TLS)."
  value       = module.msk.bootstrap_brokers_tls
}

output "acm_certificate_arn" {
  description = "ACM certificate ARN for the platform domain."
  value       = module.networking.acm_certificate_arn
}

output "ingress_dns" {
  description = "Platform ingress FQDN."
  value       = module.networking.ingress_dns_fqdn
}

output "oidc_provider_arn" {
  description = "EKS OIDC provider ARN — used for additional IRSA role configuration."
  value       = module.eks.oidc_provider_arn
}

output "external_secrets_role_arn" {
  description = "IRSA role ARN for External Secrets Operator."
  value       = module.iam.external_secrets_role_arn
}

output "cluster_autoscaler_role_arn" {
  description = "IRSA role ARN for Cluster Autoscaler."
  value       = module.iam.cluster_autoscaler_role_arn
}

output "aws_lb_controller_role_arn" {
  description = "IRSA role ARN for AWS Load Balancer Controller."
  value       = module.iam.aws_lb_controller_role_arn
}

output "app_role_arns" {
  description = "Map of application IRSA role ARNs."
  value       = module.iam.app_role_arns
}

output "sns_alerts_arn" {
  description = "SNS topic ARN for production alerts."
  value       = module.monitoring.sns_topic_arn
}

output "amp_workspace_endpoint" {
  description = "Amazon Managed Prometheus remote-write endpoint."
  value       = module.monitoring.amp_workspace_endpoint
}
