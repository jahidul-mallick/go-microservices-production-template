variable "project" {
  description = "Project name used across all modules."
  type        = string
  default     = "goplatform"
}

variable "environment" {
  description = "Environment name."
  type        = string
  default     = "dev"
}

variable "owner" {
  description = "Team owner for tagging."
  type        = string
  default     = "platform-team"
}

variable "aws_region" {
  description = "AWS region for the dev environment."
  type        = string
  default     = "us-east-1"
}

variable "alert_email" {
  description = "Email for CloudWatch alarm notifications."
  type        = string
  default     = ""
}

variable "app_irsa_configs" {
  description = "Per-app IRSA configs — see iam module for schema."
  type = map(object({
    namespace       = string
    service_account = string
    secret_arns     = list(string)
  }))
  default = {}
}
