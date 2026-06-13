variable "project" {
  description = "Project name used in resource names and tags."
  type        = string
}

variable "environment" {
  description = "Deployment environment: dev | staging | prod."
  type        = string
}

variable "owner" {
  description = "Team or individual that owns this environment."
  type        = string
  default     = "platform-team"
}

variable "alert_email" {
  description = "Email address to receive CloudWatch alarm notifications via SNS."
  type        = string
  default     = ""
}

# ── CloudWatch Log Groups ─────────────────────────────────────────────────────

variable "app_log_retention_days" {
  description = "Retention in days for application-level CloudWatch log groups."
  type        = number
  default     = 30
}

# ── RDS Alarms ────────────────────────────────────────────────────────────────

variable "rds_instance_id" {
  description = "RDS instance identifier — used to scope CloudWatch metric alarms."
  type        = string
  default     = ""
}

variable "rds_cpu_threshold_percent" {
  description = "RDS CPU utilization alarm threshold (percent)."
  type        = number
  default     = 80
}

variable "rds_connections_threshold" {
  description = "RDS DatabaseConnections alarm threshold."
  type        = number
  default     = 100
}

variable "rds_free_storage_threshold_bytes" {
  description = "RDS FreeStorageSpace alarm threshold in bytes. Default 5 GiB."
  type        = number
  default     = 5368709120
}

# ── ElastiCache Alarms ────────────────────────────────────────────────────────

variable "elasticache_cluster_id" {
  description = "ElastiCache replication group ID — used to scope CloudWatch alarms."
  type        = string
  default     = ""
}

variable "elasticache_cpu_threshold_percent" {
  description = "ElastiCache EngineCPUUtilization alarm threshold (percent)."
  type        = number
  default     = 80
}

variable "elasticache_evictions_threshold" {
  description = "ElastiCache Evictions alarm threshold (evictions per evaluation period)."
  type        = number
  default     = 100
}

# ── MSK Alarms ────────────────────────────────────────────────────────────────

variable "msk_cluster_name" {
  description = "MSK cluster name — used to scope CloudWatch alarms."
  type        = string
  default     = ""
}

variable "msk_disk_used_threshold_percent" {
  description = "MSK KafkaDataLogsDiskUsed alarm threshold (percent)."
  type        = number
  default     = 80
}

# ── Amazon Managed Prometheus (optional) ──────────────────────────────────────

variable "enable_managed_prometheus" {
  description = <<-EOT
    Enable Amazon Managed Prometheus (AMP) workspace. When true, the in-cluster
    Prometheus can remote-write to AMP for long-term storage and cross-cluster
    querying. Adds ~$0.90/million samples ingested.
  EOT
  type        = bool
  default     = false
}

variable "tags" {
  description = "Additional tags to merge onto all resources."
  type        = map(string)
  default     = {}
}
