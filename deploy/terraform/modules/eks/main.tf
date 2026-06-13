# ─────────────────────────────────────────────────────────────────────────────
# Module: eks
# Purpose: EKS cluster, managed node groups, OIDC provider (IRSA), and add-ons.
#
# Design decisions:
#   • Managed node groups (not self-managed) — AWS patches the node AMI;
#     control-plane upgrades just require a version bump + `terraform apply`.
#   • OIDC provider is created from the cluster's TLS certificate fingerprint
#     and is used by the iam module to issue pod-level IAM credentials (IRSA).
#   • All five control-plane log types enabled by default — critical for
#     security auditing in prod (API, audit, authenticator, controllers).
#   • EKS add-ons pinned to LATEST at apply time; consider specifying explicit
#     addon_version values for truly reproducible prod applies.
#   • EBS CSI driver add-on requires an IRSA role; pass the ARN from iam module.
# ─────────────────────────────────────────────────────────────────────────────

locals {
  name_prefix = "${var.project}-${var.environment}"

  common_tags = merge(
    {
      project     = var.project
      environment = var.environment
      owner       = var.owner
      "managed-by" = "terraform"
    },
    var.tags,
  )
}

data "aws_partition" "current" {}
data "aws_caller_identity" "current" {}
data "aws_region" "current" {}

# ── IAM Role for EKS Control Plane ───────────────────────────────────────────

resource "aws_iam_role" "cluster" {
  name = "${local.name_prefix}-eks-cluster-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "eks.amazonaws.com" }
      Action    = "sts:AssumeRole"
    }]
  })

  tags = local.common_tags
}

resource "aws_iam_role_policy_attachment" "cluster_policy" {
  policy_arn = "arn:${data.aws_partition.current.partition}:iam::aws:policy/AmazonEKSClusterPolicy"
  role       = aws_iam_role.cluster.name
}

resource "aws_iam_role_policy_attachment" "cluster_vpc_policy" {
  policy_arn = "arn:${data.aws_partition.current.partition}:iam::aws:policy/AmazonEKSVPCResourceController"
  role       = aws_iam_role.cluster.name
}

# ── Cluster Security Group ────────────────────────────────────────────────────
# EKS creates its own managed cluster SG; we create an ADDITIONAL SG so we can
# precisely control which other SGs (e.g. RDS, ElastiCache) can reference it.

resource "aws_security_group" "cluster" {
  name        = "${local.name_prefix}-eks-cluster-sg"
  description = "Additional SG on EKS cluster control plane — referenced by data-tier SGs."
  vpc_id      = var.vpc_id

  # Control plane only initiates outbound; ingress is via the managed cluster SG.
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
    description = "Allow all outbound."
  }

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-eks-cluster-sg"
  })
}

# ── Node IAM Role ─────────────────────────────────────────────────────────────

resource "aws_iam_role" "node" {
  name = "${local.name_prefix}-eks-node-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Principal = { Service = "ec2.amazonaws.com" }
      Action    = "sts:AssumeRole"
    }]
  })

  tags = local.common_tags
}

resource "aws_iam_role_policy_attachment" "node_worker_policy" {
  policy_arn = "arn:${data.aws_partition.current.partition}:iam::aws:policy/AmazonEKSWorkerNodePolicy"
  role       = aws_iam_role.node.name
}

resource "aws_iam_role_policy_attachment" "node_cni_policy" {
  policy_arn = "arn:${data.aws_partition.current.partition}:iam::aws:policy/AmazonEKS_CNI_Policy"
  role       = aws_iam_role.node.name
}

resource "aws_iam_role_policy_attachment" "node_ecr_readonly" {
  # Required for pulling public ECR images; even if using GHCR, awsnodeplugin
  # needs ECR access for node-level bootstrap images.
  policy_arn = "arn:${data.aws_partition.current.partition}:iam::aws:policy/AmazonEC2ContainerRegistryReadOnly"
  role       = aws_iam_role.node.name
}

resource "aws_iam_role_policy_attachment" "node_ssm" {
  # Allows SSM Session Manager for node debugging without SSH/bastion.
  policy_arn = "arn:${data.aws_partition.current.partition}:iam::aws:policy/AmazonSSMManagedInstanceCore"
  role       = aws_iam_role.node.name
}

# ── EKS Cluster ───────────────────────────────────────────────────────────────

resource "aws_eks_cluster" "this" {
  name     = var.cluster_name
  version  = var.kubernetes_version
  role_arn = aws_iam_role.cluster.arn

  vpc_config {
    subnet_ids              = var.private_subnet_ids
    security_group_ids      = [aws_security_group.cluster.id]
    endpoint_private_access = true
    endpoint_public_access  = var.cluster_endpoint_public_access
    public_access_cidrs     = var.cluster_endpoint_public_access_cidrs
  }

  # Enable all requested log types (API, audit, authenticator, controllers).
  enabled_cluster_log_types = var.cluster_log_types

  # Encryption config for Kubernetes secrets at rest using AWS KMS.
  encryption_config {
    provider {
      key_arn = aws_kms_key.eks.arn
    }
    resources = ["secrets"]
  }

  tags = merge(local.common_tags, {
    Name = var.cluster_name
  })

  depends_on = [
    aws_iam_role_policy_attachment.cluster_policy,
    aws_iam_role_policy_attachment.cluster_vpc_policy,
    aws_cloudwatch_log_group.cluster,
  ]
}

# Pre-create the log group so we can control retention.
# EKS creates it automatically but does not set retention.
resource "aws_cloudwatch_log_group" "cluster" {
  name              = "/aws/eks/${var.cluster_name}/cluster"
  retention_in_days = var.control_plane_log_retention_days

  tags = merge(local.common_tags, {
    Name = "${var.cluster_name}-control-plane-logs"
  })
}

# ── KMS key for EKS secrets encryption ───────────────────────────────────────

resource "aws_kms_key" "eks" {
  description             = "EKS secrets encryption key for ${var.cluster_name}"
  deletion_window_in_days = 30
  enable_key_rotation     = true

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-eks-secrets-key"
  })
}

resource "aws_kms_alias" "eks" {
  name          = "alias/${local.name_prefix}-eks-secrets"
  target_key_id = aws_kms_key.eks.key_id
}

# ── OIDC Provider (IRSA) ──────────────────────────────────────────────────────
# Enables pods to assume IAM roles via projected service account tokens.
# See: https://docs.aws.amazon.com/eks/latest/userguide/iam-roles-for-service-accounts.html

data "tls_certificate" "cluster" {
  url = aws_eks_cluster.this.identity[0].oidc[0].issuer
}

resource "aws_iam_openid_connect_provider" "this" {
  client_id_list  = ["sts.amazonaws.com"]
  thumbprint_list = [data.tls_certificate.cluster.certificates[0].sha1_fingerprint]
  url             = aws_eks_cluster.this.identity[0].oidc[0].issuer

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-oidc-provider"
  })
}

# ── On-Demand Managed Node Group ──────────────────────────────────────────────

resource "aws_eks_node_group" "ondemand" {
  cluster_name    = aws_eks_cluster.this.name
  node_group_name = "${local.name_prefix}-ondemand"
  node_role_arn   = aws_iam_role.node.arn
  subnet_ids      = var.private_subnet_ids
  instance_types  = var.ondemand_node_instance_types
  disk_size       = var.ondemand_node_disk_size_gb

  capacity_type = "ON_DEMAND"

  scaling_config {
    min_size     = var.ondemand_node_min_size
    max_size     = var.ondemand_node_max_size
    desired_size = var.ondemand_node_desired_size
  }

  update_config {
    # Rolling update: at most 1 node unavailable at a time for zero-downtime upgrades.
    max_unavailable = 1
  }

  labels = {
    "node.kubernetes.io/capacity-type" = "on-demand"
    "node.kubernetes.io/environment"   = var.environment
  }

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-ondemand-node"
    # Cluster Autoscaler requires these tags to discover and scale this group.
    "k8s.io/cluster-autoscaler/${var.cluster_name}" = "owned"
    "k8s.io/cluster-autoscaler/enabled"             = "true"
  })

  depends_on = [
    aws_iam_role_policy_attachment.node_worker_policy,
    aws_iam_role_policy_attachment.node_cni_policy,
    aws_iam_role_policy_attachment.node_ecr_readonly,
  ]

  lifecycle {
    # Ignore desired_size changes — Cluster Autoscaler manages this at runtime.
    ignore_changes = [scaling_config[0].desired_size]
  }
}

# ── Spot Managed Node Group (optional) ────────────────────────────────────────

resource "aws_eks_node_group" "spot" {
  count = var.enable_spot_node_group ? 1 : 0

  cluster_name    = aws_eks_cluster.this.name
  node_group_name = "${local.name_prefix}-spot"
  node_role_arn   = aws_iam_role.node.arn
  subnet_ids      = var.private_subnet_ids
  instance_types  = var.spot_node_instance_types # Multiple types reduce interruption risk.
  disk_size       = var.spot_node_disk_size_gb

  capacity_type = "SPOT"

  scaling_config {
    min_size     = var.spot_node_min_size
    max_size     = var.spot_node_max_size
    desired_size = var.spot_node_desired_size
  }

  update_config {
    max_unavailable = 1
  }

  labels = {
    "node.kubernetes.io/capacity-type" = "spot"
    "node.kubernetes.io/environment"   = var.environment
  }

  taint {
    # Taint spot nodes so only workloads tolerating interruptions are scheduled here.
    key    = "spot"
    value  = "true"
    effect = "NO_SCHEDULE"
  }

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-spot-node"
    "k8s.io/cluster-autoscaler/${var.cluster_name}" = "owned"
    "k8s.io/cluster-autoscaler/enabled"             = "true"
  })

  depends_on = [
    aws_iam_role_policy_attachment.node_worker_policy,
    aws_iam_role_policy_attachment.node_cni_policy,
    aws_iam_role_policy_attachment.node_ecr_readonly,
  ]

  lifecycle {
    ignore_changes = [scaling_config[0].desired_size]
  }
}

# ── EKS Add-ons ───────────────────────────────────────────────────────────────
# Using managed add-ons means AWS handles security patches.
# Specify addon_version explicitly in prod for reproducible applies.

resource "aws_eks_addon" "vpc_cni" {
  cluster_name  = aws_eks_cluster.this.name
  addon_name    = "vpc-cni"
  # IRSA for vpc-cni would be set here via service_account_role_arn if needed.
  # The node role already has AmazonEKS_CNI_Policy, which suffices for most setups.

  tags = local.common_tags
}

resource "aws_eks_addon" "coredns" {
  cluster_name = aws_eks_cluster.this.name
  addon_name   = "coredns"

  tags = local.common_tags

  depends_on = [aws_eks_node_group.ondemand]
}

resource "aws_eks_addon" "kube_proxy" {
  cluster_name = aws_eks_cluster.this.name
  addon_name   = "kube-proxy"

  tags = local.common_tags
}

resource "aws_eks_addon" "ebs_csi_driver" {
  cluster_name             = aws_eks_cluster.this.name
  addon_name               = "aws-ebs-csi-driver"
  service_account_role_arn = var.ebs_csi_driver_role_arn != "" ? var.ebs_csi_driver_role_arn : null

  tags = local.common_tags

  depends_on = [aws_eks_node_group.ondemand]
}
