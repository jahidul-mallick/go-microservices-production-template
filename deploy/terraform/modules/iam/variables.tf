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

variable "oidc_provider_arn" {
  description = "ARN of the EKS cluster OIDC provider — output of the eks module."
  type        = string
}

variable "oidc_provider_url" {
  description = "URL of the EKS cluster OIDC provider WITHOUT the https:// prefix — output of the eks module."
  type        = string
}

# ── External Secrets Operator ─────────────────────────────────────────────────

variable "external_secrets_namespace" {
  description = "Kubernetes namespace where External Secrets Operator is deployed."
  type        = string
  default     = "external-secrets"
}

variable "external_secrets_service_account" {
  description = "Kubernetes service account name for External Secrets Operator."
  type        = string
  default     = "external-secrets"
}

# ── Cluster Autoscaler ────────────────────────────────────────────────────────

variable "cluster_autoscaler_namespace" {
  description = "Kubernetes namespace where Cluster Autoscaler is deployed."
  type        = string
  default     = "kube-system"
}

variable "cluster_autoscaler_service_account" {
  description = "Kubernetes service account name for Cluster Autoscaler."
  type        = string
  default     = "cluster-autoscaler"
}

variable "cluster_name" {
  description = "EKS cluster name — used to scope Cluster Autoscaler permissions to this cluster only."
  type        = string
}

# ── AWS Load Balancer Controller ──────────────────────────────────────────────

variable "aws_lb_controller_namespace" {
  description = "Kubernetes namespace where the AWS Load Balancer Controller is deployed."
  type        = string
  default     = "kube-system"
}

variable "aws_lb_controller_service_account" {
  description = "Kubernetes service account name for the AWS Load Balancer Controller."
  type        = string
  default     = "aws-load-balancer-controller"
}

# ── EBS CSI Driver ────────────────────────────────────────────────────────────

variable "ebs_csi_namespace" {
  description = "Kubernetes namespace where the EBS CSI driver is deployed."
  type        = string
  default     = "kube-system"
}

variable "ebs_csi_service_account" {
  description = "Kubernetes service account name for the EBS CSI driver."
  type        = string
  default     = "ebs-csi-controller-sa"
}

# ── Per-app IRSA configurations ───────────────────────────────────────────────

variable "app_irsa_configs" {
  description = <<-EOT
    Map of per-application IRSA configurations. Each entry creates an IAM role
    that the specified service account can assume, and grants read access to
    the specified Secrets Manager secret ARNs.

    Example:
      {
        "user-service" = {
          namespace        = "platform"
          service_account  = "user-service"
          secret_arns      = ["arn:aws:secretsmanager:..."]
        }
      }
  EOT
  type = map(object({
    namespace       = string
    service_account = string
    secret_arns     = list(string)
  }))
  default = {}
}

variable "tags" {
  description = "Additional tags to merge onto all resources."
  type        = map(string)
  default     = {}
}
