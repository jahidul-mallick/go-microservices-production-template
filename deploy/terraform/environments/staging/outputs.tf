output "vpc_id" {
  description = "VPC ID."
  value       = module.vpc.vpc_id
}

output "cluster_name" {
  description = "EKS cluster name."
  value       = module.eks.cluster_name
}

output "cluster_endpoint" {
  description = "EKS API endpoint."
  value       = module.eks.cluster_endpoint
}

output "kubeconfig_command" {
  description = "Command to configure kubectl."
  value       = module.eks.kubeconfig_command
}

output "rds_endpoint" {
  description = "RDS endpoint."
  value       = module.rds.db_endpoint
}

output "rds_secret_arn" {
  description = "RDS credentials secret ARN."
  value       = module.rds.secret_arn
}

output "redis_primary_endpoint" {
  description = "Redis primary endpoint."
  value       = module.elasticache.primary_endpoint
}

output "redis_secret_arn" {
  description = "Redis auth token secret ARN."
  value       = module.elasticache.secret_arn
}

output "kafka_bootstrap_tls" {
  description = "MSK TLS bootstrap brokers."
  value       = module.msk.bootstrap_brokers_tls
}

output "acm_certificate_arn" {
  description = "ACM certificate ARN (empty if not configured)."
  value       = module.networking.acm_certificate_arn
}

output "external_secrets_role_arn" {
  description = "External Secrets Operator IRSA role ARN."
  value       = module.iam.external_secrets_role_arn
}

output "aws_lb_controller_role_arn" {
  description = "AWS Load Balancer Controller IRSA role ARN."
  value       = module.iam.aws_lb_controller_role_arn
}

output "sns_alerts_arn" {
  description = "SNS alert topic ARN."
  value       = module.monitoring.sns_topic_arn
}
