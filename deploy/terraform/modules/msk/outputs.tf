output "cluster_arn" {
  description = "ARN of the MSK cluster."
  value       = aws_msk_cluster.this.arn
}

output "cluster_name" {
  description = "Name of the MSK cluster."
  value       = aws_msk_cluster.this.cluster_name
}

output "bootstrap_brokers_plaintext" {
  description = "Bootstrap broker string for plaintext connections (port 9092). Empty if plaintext disabled."
  value       = var.enable_plaintext ? aws_msk_cluster.this.bootstrap_brokers : ""
}

output "bootstrap_brokers_tls" {
  description = "Bootstrap broker string for TLS connections (port 9094). Use this in prod."
  value       = var.enable_tls ? aws_msk_cluster.this.bootstrap_brokers_tls : ""
}

output "zookeeper_connect_string" {
  description = "ZooKeeper connection string (used by legacy tools; prefer broker API where possible)."
  value       = aws_msk_cluster.this.zookeeper_connect_string
}

output "security_group_id" {
  description = "Security group ID for the MSK cluster."
  value       = aws_security_group.msk.id
}

output "kms_key_arn" {
  description = "KMS key ARN used for MSK at-rest encryption."
  value       = aws_kms_key.msk.arn
}
