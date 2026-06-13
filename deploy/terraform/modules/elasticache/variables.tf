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
  description = "VPC ID where ElastiCache will be placed."
  type        = string
}

variable "private_subnet_ids" {
  description = "Private subnet IDs for the ElastiCache subnet group."
  type        = list(string)
}

variable "node_security_group_id" {
  description = "EKS node security group ID — Redis will accept port 6379 from this SG only."
  type        = string
}

variable "node_type" {
  description = "ElastiCache node type. dev: cache.t3.micro; prod: cache.r6g.large."
  type        = string
  default     = "cache.t3.micro"
}

variable "num_cache_clusters" {
  description = "Number of cache clusters (nodes) in the replication group. 1 = no replica (dev); 2+ = primary + replicas (prod)."
  type        = number
  default     = 1
}

variable "redis_engine_version" {
  description = "Redis engine version."
  type        = string
  default     = "7.1"
}

variable "cluster_mode_enabled" {
  description = <<-EOT
    Enable Redis Cluster Mode (sharding). When true, data is partitioned across
    multiple shards; num_node_groups and replicas_per_node_group take effect.
    Note: cluster mode is not compatible with certain Redis commands (e.g. MULTI/EXEC across keys).
  EOT
  type        = bool
  default     = false
}

variable "num_node_groups" {
  description = "Number of shard groups (only relevant when cluster_mode_enabled = true)."
  type        = number
  default     = 1
}

variable "replicas_per_node_group" {
  description = "Replicas per node group (only relevant when cluster_mode_enabled = true)."
  type        = number
  default     = 1
}

variable "automatic_failover_enabled" {
  description = "Enable automatic failover. Required when num_cache_clusters > 1. Set true in prod."
  type        = bool
  default     = false
}

variable "multi_az_enabled" {
  description = "Enable Multi-AZ with automatic failover. Requires automatic_failover_enabled = true."
  type        = bool
  default     = false
}

variable "snapshot_retention_limit" {
  description = "Number of daily snapshots to retain. 0 disables snapshots."
  type        = number
  default     = 1
}

variable "at_rest_encryption_enabled" {
  description = "Enable encryption at rest for Redis data."
  type        = bool
  default     = true
}

variable "transit_encryption_enabled" {
  description = "Enable TLS in-transit encryption. Requires clients to use TLS."
  type        = bool
  default     = true
}

variable "tags" {
  description = "Additional tags to merge onto all resources."
  type        = map(string)
  default     = {}
}
