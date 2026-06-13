variable "project" {
  description = "Project name."
  type        = string
  default     = "goplatform"
}

variable "environment" {
  description = "Environment name."
  type        = string
  default     = "staging"
}

variable "owner" {
  description = "Team owner."
  type        = string
  default     = "platform-team"
}

variable "aws_region" {
  description = "AWS region."
  type        = string
  default     = "us-east-1"
}

variable "alert_email" {
  description = "Email for alarm notifications."
  type        = string
  default     = ""
}

variable "domain_name" {
  description = "Domain for ACM certificate (e.g. staging.platform.example.com)."
  type        = string
  default     = ""
}

variable "route53_zone_id" {
  description = "Route53 zone ID for ACM DNS validation and ingress record."
  type        = string
  default     = ""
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
