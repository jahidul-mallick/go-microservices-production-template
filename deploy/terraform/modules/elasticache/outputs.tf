output "replication_group_id" {
  description = "ElastiCache replication group ID."
  value       = aws_elasticache_replication_group.this.id
}

output "primary_endpoint" {
  description = "Primary endpoint for write operations."
  value       = aws_elasticache_replication_group.this.primary_endpoint_address
}

output "reader_endpoint" {
  description = "Reader endpoint for read operations (load-balanced across replicas)."
  value       = aws_elasticache_replication_group.this.reader_endpoint_address
}

output "port" {
  description = "Redis port (6379)."
  value       = 6379
}

output "secret_arn" {
  description = "ARN of Secrets Manager secret containing Redis auth token and endpoints."
  value       = aws_secretsmanager_secret.redis.arn
}

output "secret_name" {
  description = "Name of the Secrets Manager secret."
  value       = aws_secretsmanager_secret.redis.name
}

output "security_group_id" {
  description = "ID of the Redis security group."
  value       = aws_security_group.redis.id
}
