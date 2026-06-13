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
  description = "VPC ID where shared networking resources will be created."
  type        = string
}

# ── ACM Certificate (optional) ────────────────────────────────────────────────

variable "enable_acm_certificate" {
  description = "Create an ACM certificate for the platform domain. Set true when a Route53 zone exists."
  type        = bool
  default     = false
}

variable "domain_name" {
  description = "Primary domain for the ACM certificate (e.g. platform.example.com)."
  type        = string
  default     = ""
}

variable "san_domains" {
  description = "Subject Alternative Names to add to the ACM certificate."
  type        = list(string)
  default     = []
}

variable "route53_zone_id" {
  description = "Route53 hosted zone ID for DNS validation of the ACM certificate."
  type        = string
  default     = ""
}

# ── Route53 Ingress Record (optional) ─────────────────────────────────────────

variable "enable_ingress_dns_record" {
  description = "Create a Route53 alias record pointing to the platform ingress ALB."
  type        = bool
  default     = false
}

variable "ingress_alb_dns_name" {
  description = "DNS name of the ALB created by the AWS Load Balancer Controller."
  type        = string
  default     = ""
}

variable "ingress_alb_zone_id" {
  description = "Hosted zone ID of the ALB (from the ALB's hosted zone, not Route53). Required for alias records."
  type        = string
  default     = ""
}

variable "tags" {
  description = "Additional tags to merge onto all resources."
  type        = map(string)
  default     = {}
}
