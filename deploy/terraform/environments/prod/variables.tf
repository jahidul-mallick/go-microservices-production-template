variable "project" {
  description = "Project name."
  type        = string
  default     = "goplatform"
}

variable "environment" {
  description = "Environment name."
  type        = string
  default     = "prod"
}

variable "owner" {
  description = "Team owner."
  type        = string
  default     = "platform-team"
}

variable "aws_region" {
  description = "AWS region for prod."
  type        = string
  default     = "us-east-1"
}

variable "alert_email" {
  description = "Email for CloudWatch alarm notifications."
  type        = string
}

variable "domain_name" {
  description = "Primary domain name (e.g. platform.example.com)."
  type        = string
}

variable "san_domains" {
  description = "Subject Alternative Names for the ACM certificate."
  type        = list(string)
  default     = []
}

variable "route53_zone_id" {
  description = "Route53 hosted zone ID."
  type        = string
}

variable "cluster_endpoint_public_access_cidrs" {
  description = "CIDRs allowed to reach the EKS public API endpoint. Restrict to corporate egress IPs."
  type        = list(string)
  # IMPORTANT: set this to your corporate VPN/NAT IP range, e.g. ["203.0.113.0/24"]
  default = ["0.0.0.0/0"] # Override in terraform.tfvars!
}

variable "app_irsa_configs" {
  description = "Per-app IRSA configs."
  type = map(object({
    namespace       = string
    service_account = string
    secret_arns     = list(string)
  }))
  default = {}
}
