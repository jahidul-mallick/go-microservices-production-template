output "vpc_id" {
  description = "VPC ID."
  value       = module.vpc.vpc_id
}

output "cluster_name" {
  description = "EKS cluster name."
  value       = module.eks.cluster_name
}

output "cluster_endpoint" {
  description = "EKS cluster API endpoint."
  value       = module.eks.cluster_endpoint
}

output "kubeconfig_command" {
  description = "Command to update local kubeconfig."
  value       = module.eks.kubeconfig_command
}

output "rds_endpoint" {
  description = "RDS endpoint (host:port)."
  value       = module.rds.db_endpoint
}

output "rds_secret_arn" {
  description = "ARN of RDS credentials secret in Secrets Manager."
  value       = module.rds.secret_arn
}

output "redis_primary_endpoint" {
  description = "Redis primary endpoint."
  value       = module.elasticache.primary_endpoint
}

output "redis_secret_arn" {
  description = "ARN of Redis auth token secret."
  value       = module.elasticache.secret_arn
}

output "kafka_bootstrap_plaintext" {
  description = "MSK bootstrap brokers (plaintext)."
  value       = module.msk.bootstrap_brokers_plaintext
}

output "kafka_bootstrap_tls" {
  description = "MSK bootstrap brokers (TLS)."
  value       = module.msk.bootstrap_brokers_tls
}

output "external_secrets_role_arn" {
  description = "IRSA role ARN for External Secrets Operator."
  value       = module.iam.external_secrets_role_arn
}

output "sns_alerts_arn" {
  description = "SNS topic ARN for alerts."
  value       = module.monitoring.sns_topic_arn
}
