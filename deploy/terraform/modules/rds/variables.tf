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

variable "vpc_id" {
  description = "VPC ID where the RDS instance will be placed."
  type        = string
}

variable "private_subnet_ids" {
  description = "Private subnet IDs for the RDS subnet group (need at least 2 AZs for multi-AZ)."
  type        = list(string)
}

variable "node_security_group_id" {
  description = "EKS node security group ID — RDS will accept port 5432 from this SG only."
  type        = string
}

variable "db_name" {
  description = "Name of the initial database to create."
  type        = string
  default     = "platform"
}

variable "db_username" {
  description = "Master username for the RDS instance."
  type        = string
  default     = "platformadmin"
  sensitive   = true
}

variable "engine_version" {
  description = "PostgreSQL engine version. Check AWS RDS supported versions before changing."
  type        = string
  default     = "16.3"
}

variable "instance_class" {
  description = "RDS instance type. dev: db.t3.micro; prod: db.r6g.large or larger."
  type        = string
  default     = "db.t3.micro"
}

variable "allocated_storage_gb" {
  description = "Initial allocated storage in GiB."
  type        = number
  default     = 20
}

variable "max_allocated_storage_gb" {
  description = "Upper limit for RDS storage auto-scaling in GiB. Set to 0 to disable autoscaling."
  type        = number
  default     = 100
}

variable "multi_az" {
  description = <<-EOT
    Enable Multi-AZ deployment for RDS (synchronous standby in another AZ).
    Set true in prod for HA and automatic failover. Doubles instance cost.
  EOT
  type        = bool
  default     = false
}

variable "backup_retention_days" {
  description = "Number of days to retain automated backups. 0 disables backups (not recommended in prod)."
  type        = number
  default     = 7
}

variable "deletion_protection" {
  description = "Enable RDS deletion protection. Set true in prod to prevent accidental drops."
  type        = bool
  default     = false
}

variable "skip_final_snapshot" {
  description = "If false, a final snapshot is taken before deletion. Set false in prod."
  type        = bool
  default     = true
}

variable "enhanced_monitoring_interval" {
  description = "Enhanced monitoring interval in seconds. 0 disables. Valid: 0, 1, 5, 10, 15, 30, 60."
  type        = number
  default     = 60
}

variable "performance_insights_enabled" {
  description = "Enable Performance Insights for query-level diagnostics."
  type        = bool
  default     = false
}

variable "performance_insights_retention_days" {
  description = "Retention period for Performance Insights data (7 free, 93–731 paid)."
  type        = number
  default     = 7
}

variable "tags" {
  description = "Additional tags to merge onto all resources."
  type        = map(string)
  default     = {}
}
