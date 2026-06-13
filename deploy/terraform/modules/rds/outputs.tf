output "db_instance_id" {
  description = "RDS instance identifier."
  value       = aws_db_instance.this.id
}

output "db_endpoint" {
  description = "RDS instance endpoint (host:port). Do not hardcode — use the Secrets Manager DSN instead."
  value       = "${aws_db_instance.this.address}:${aws_db_instance.this.port}"
}

output "db_address" {
  description = "RDS instance hostname (without port)."
  value       = aws_db_instance.this.address
}

output "db_port" {
  description = "RDS instance port (always 5432 for PostgreSQL)."
  value       = aws_db_instance.this.port
}

output "db_name" {
  description = "Initial database name."
  value       = aws_db_instance.this.db_name
}

output "secret_arn" {
  description = "ARN of the Secrets Manager secret containing DB credentials (username, password, DSN)."
  value       = aws_secretsmanager_secret.db.arn
}

output "secret_name" {
  description = "Name of the Secrets Manager secret — use with External Secrets Operator."
  value       = aws_secretsmanager_secret.db.name
}

output "kms_key_arn" {
  description = "KMS key ARN used for RDS storage encryption."
  value       = aws_kms_key.rds.arn
}

output "security_group_id" {
  description = "RDS security group ID."
  value       = aws_security_group.rds.id
}
