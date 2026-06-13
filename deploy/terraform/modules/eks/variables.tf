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

variable "cluster_name" {
  description = "EKS cluster name. Must be unique in the account/region."
  type        = string
}

variable "kubernetes_version" {
  description = "EKS Kubernetes version. Pin to a specific minor version; check EKS release calendar before upgrading."
  type        = string
  default     = "1.30"
}

variable "vpc_id" {
  description = "ID of the VPC to deploy the cluster into."
  type        = string
}

variable "private_subnet_ids" {
  description = "List of private subnet IDs for EKS node groups. Must span at least 2 AZs."
  type        = list(string)
}

variable "cluster_endpoint_public_access" {
  description = "Whether the EKS API endpoint is publicly accessible. Set false to require VPN/bastion."
  type        = bool
  default     = true
}

variable "cluster_endpoint_public_access_cidrs" {
  description = "CIDRs that can reach the public API endpoint. Restrict to corporate egress IPs in prod."
  type        = list(string)
  default     = ["0.0.0.0/0"]
}

variable "cluster_log_types" {
  description = "EKS control-plane log types to enable. All five recommended for prod."
  type        = list(string)
  default     = ["api", "audit", "authenticator", "controllerManager", "scheduler"]
}

variable "control_plane_log_retention_days" {
  description = "Retention in days for EKS control-plane CloudWatch log group."
  type        = number
  default     = 90
}

# ── On-demand node group ───────────────────────────────────────────────────────

variable "ondemand_node_instance_types" {
  description = "EC2 instance types for the on-demand managed node group."
  type        = list(string)
  default     = ["t3.medium"]
}

variable "ondemand_node_min_size" {
  description = "Minimum number of on-demand nodes."
  type        = number
  default     = 1
}

variable "ondemand_node_max_size" {
  description = "Maximum number of on-demand nodes."
  type        = number
  default     = 5
}

variable "ondemand_node_desired_size" {
  description = "Desired number of on-demand nodes at initial apply."
  type        = number
  default     = 2
}

variable "ondemand_node_disk_size_gb" {
  description = "EBS root volume size in GiB for on-demand nodes."
  type        = number
  default     = 50
}

# ── Spot node group (optional) ────────────────────────────────────────────────

variable "enable_spot_node_group" {
  description = "Enable a spot-instance managed node group alongside on-demand. Good for batch/CI workloads."
  type        = bool
  default     = false
}

variable "spot_node_instance_types" {
  description = "EC2 instance types for the spot managed node group. Use diverse types to reduce interruptions."
  type        = list(string)
  default     = ["m5.large", "m5a.large", "m5d.large", "m4.large"]
}

variable "spot_node_min_size" {
  description = "Minimum number of spot nodes."
  type        = number
  default     = 0
}

variable "spot_node_max_size" {
  description = "Maximum number of spot nodes."
  type        = number
  default     = 10
}

variable "spot_node_desired_size" {
  description = "Desired number of spot nodes at initial apply."
  type        = number
  default     = 0
}

variable "spot_node_disk_size_gb" {
  description = "EBS root volume size in GiB for spot nodes."
  type        = number
  default     = 50
}

# ── EKS Add-ons ───────────────────────────────────────────────────────────────

variable "ebs_csi_driver_role_arn" {
  description = "IRSA role ARN for the aws-ebs-csi-driver add-on. Created by the iam module."
  type        = string
  default     = ""
}

variable "tags" {
  description = "Additional tags to merge onto all resources."
  type        = map(string)
  default     = {}
}
