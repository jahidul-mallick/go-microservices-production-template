variable "project" {
  description = "Project name — used in Name tags and resource prefixes."
  type        = string
}

variable "environment" {
  description = "Deployment environment: dev | staging | prod."
  type        = string
  validation {
    condition     = contains(["dev", "staging", "prod"], var.environment)
    error_message = "environment must be one of: dev, staging, prod."
  }
}

variable "owner" {
  description = "Team or individual that owns this environment (used in tags)."
  type        = string
  default     = "platform-team"
}

variable "aws_region" {
  description = "AWS region to deploy into."
  type        = string
}

variable "vpc_cidr" {
  description = "CIDR block for the VPC. Must be at least /20 to accommodate 3 AZs × 2 subnet tiers."
  type        = string
  default     = "10.0.0.0/16"
}

variable "public_subnet_cidrs" {
  description = "List of CIDR blocks for public subnets — one per AZ (must have exactly 3 entries)."
  type        = list(string)
  default     = ["10.0.0.0/24", "10.0.1.0/24", "10.0.2.0/24"]
}

variable "private_subnet_cidrs" {
  description = "List of CIDR blocks for private subnets — one per AZ (must have exactly 3 entries)."
  type        = list(string)
  default     = ["10.0.10.0/23", "10.0.12.0/23", "10.0.14.0/23"]
}

variable "availability_zones" {
  description = "List of AZs to use. Defaults to 3 AZs in the chosen region."
  type        = list(string)
  default     = []
  # If empty, the module looks up the first 3 available AZs via data source.
}

variable "single_nat_gateway" {
  description = <<-EOT
    When true, provision a single shared NAT gateway (cost optimisation for dev).
    When false, each private subnet gets its own NAT gateway (HA for prod).
    Trade-off: single NAT saves ~$35/month but creates an AZ-level SPOF.
  EOT
  type        = bool
  default     = false
}

variable "enable_vpc_flow_logs" {
  description = "Enable VPC Flow Logs to CloudWatch for network visibility and compliance."
  type        = bool
  default     = true
}

variable "flow_log_retention_days" {
  description = "Retention period in days for VPC Flow Log log group."
  type        = number
  default     = 30
  validation {
    condition     = contains([1, 3, 5, 7, 14, 30, 60, 90, 120, 150, 180, 365, 400, 545, 731, 1096, 1827, 2192, 2557, 2922, 3288, 3653], var.flow_log_retention_days)
    error_message = "flow_log_retention_days must be a value accepted by CloudWatch Logs."
  }
}

variable "cluster_name" {
  description = "EKS cluster name — used to tag subnets for Kubernetes subnet auto-discovery."
  type        = string
}

variable "tags" {
  description = "Additional tags to merge onto all resources."
  type        = map(string)
  default     = {}
}
