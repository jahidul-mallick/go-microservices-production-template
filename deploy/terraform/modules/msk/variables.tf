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
  description = "VPC ID where MSK will be deployed."
  type        = string
}

variable "private_subnet_ids" {
  description = <<-EOT
    Private subnet IDs for MSK broker placement. Must have exactly as many
    entries as broker_count (one subnet per broker). Spread across AZs for HA.
  EOT
  type        = list(string)
}

variable "node_security_group_id" {
  description = "EKS node security group ID — MSK will accept Kafka ports from this SG."
  type        = string
}

variable "kafka_version" {
  description = "Apache Kafka version for MSK. Check AWS MSK supported versions."
  type        = string
  default     = "3.6.0"
}

variable "broker_instance_type" {
  description = "MSK broker instance type. dev: kafka.t3.small; prod: kafka.m5.large or larger."
  type        = string
  default     = "kafka.t3.small"
}

variable "broker_count" {
  description = "Number of broker nodes. Must be a multiple of the number of AZs (typically 3)."
  type        = number
  default     = 3
}

variable "broker_ebs_volume_size_gb" {
  description = "EBS volume size per broker in GiB. Size the volume for peak retention + overhead."
  type        = number
  default     = 100
}

variable "msk_config_properties" {
  description = <<-EOT
    Additional server properties to apply to the MSK custom configuration.
    Key-value pairs in the format accepted by Kafka server.properties.
  EOT
  type        = string
  default     = <<-EOT
    auto.create.topics.enable=false
    delete.topic.enable=true
    default.replication.factor=3
    min.insync.replicas=2
    num.io.threads=8
    num.network.threads=5
    offsets.topic.replication.factor=3
    transaction.state.log.min.isr=2
    transaction.state.log.replication.factor=3
    log.retention.hours=168
    log.segment.bytes=1073741824
    zookeeper.session.timeout.ms=18000
  EOT
}

variable "enable_plaintext" {
  description = "Enable plaintext (port 9092) listener. Disabled in prod; useful in dev for simple clients."
  type        = bool
  default     = true
}

variable "enable_tls" {
  description = "Enable TLS (port 9094) listener. Recommended for prod."
  type        = bool
  default     = true
}

variable "cloudwatch_logs_enabled" {
  description = "Enable CloudWatch log delivery for MSK broker logs."
  type        = bool
  default     = true
}

variable "log_retention_days" {
  description = "Retention in days for MSK broker CloudWatch log group."
  type        = number
  default     = 30
}

variable "tags" {
  description = "Additional tags to merge onto all resources."
  type        = map(string)
  default     = {}
}
