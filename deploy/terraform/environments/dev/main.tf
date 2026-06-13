# ─────────────────────────────────────────────────────────────────────────────
# Environment: dev
#
# Philosophy: smallest/cheapest footprint that still exercises all modules.
#   • Single NAT gateway (saves ~$70/month vs 3-AZ NAT).
#   • Single-AZ RDS, no Multi-AZ, no deletion protection.
#   • Smallest ElastiCache and MSK node types.
#   • 1 on-demand EKS node, no spot group.
#   • No ACM cert or Route53 records (use kubectl port-forward or NodePort).
#   • No AMP (CloudWatch only).
# ─────────────────────────────────────────────────────────────────────────────

locals {
  cluster_name = "${var.project}-dev"
  common_tags = {
    project     = var.project
    environment = var.environment
    owner       = var.owner
    "managed-by" = "terraform"
  }
}

# ── VPC ───────────────────────────────────────────────────────────────────────

module "vpc" {
  source = "../../modules/vpc"

  project     = var.project
  environment = var.environment
  owner       = var.owner
  aws_region  = var.aws_region
  cluster_name = local.cluster_name

  vpc_cidr             = "10.10.0.0/16"
  public_subnet_cidrs  = ["10.10.0.0/24", "10.10.1.0/24", "10.10.2.0/24"]
  private_subnet_cidrs = ["10.10.10.0/23", "10.10.12.0/23", "10.10.14.0/23"]

  # Dev cost optimisation: single NAT gateway.
  # Trade-off: if the NAT AZ goes down, all private subnets lose internet access.
  single_nat_gateway = true

  enable_vpc_flow_logs    = true
  flow_log_retention_days = 7
}

# ── IAM (IRSA) — created before EKS so we can pass ebs_csi_driver_role_arn ──

module "iam" {
  source = "../../modules/iam"

  project     = var.project
  environment = var.environment
  owner       = var.owner

  # OIDC values are populated after EKS is created.
  # On first apply, EKS must be applied before IAM IRSA roles reference the OIDC provider.
  # Use `terraform apply -target=module.eks` first if needed.
  oidc_provider_arn = module.eks.oidc_provider_arn
  oidc_provider_url = module.eks.oidc_provider_url
  cluster_name      = local.cluster_name

  app_irsa_configs = var.app_irsa_configs
}

# ── EKS ───────────────────────────────────────────────────────────────────────

module "eks" {
  source = "../../modules/eks"

  project     = var.project
  environment = var.environment
  owner       = var.owner
  cluster_name = local.cluster_name

  vpc_id             = module.vpc.vpc_id
  private_subnet_ids = module.vpc.private_subnet_ids

  kubernetes_version = "1.30"

  # Dev: smallest on-demand nodes; no spot.
  ondemand_node_instance_types = ["t3.medium"]
  ondemand_node_min_size       = 1
  ondemand_node_max_size       = 3
  ondemand_node_desired_size   = 1
  ondemand_node_disk_size_gb   = 30

  enable_spot_node_group = false

  # Allow public endpoint access in dev for convenience; restrict to office CIDR in prod.
  cluster_endpoint_public_access       = true
  cluster_endpoint_public_access_cidrs = ["0.0.0.0/0"]

  control_plane_log_retention_days = 7

  ebs_csi_driver_role_arn = module.iam.ebs_csi_driver_role_arn
}

# ── RDS ───────────────────────────────────────────────────────────────────────

module "rds" {
  source = "../../modules/rds"

  project     = var.project
  environment = var.environment
  owner       = var.owner

  vpc_id                 = module.vpc.vpc_id
  private_subnet_ids     = module.vpc.private_subnet_ids
  node_security_group_id = module.eks.node_security_group_id

  instance_class           = "db.t3.micro"
  allocated_storage_gb     = 20
  max_allocated_storage_gb = 50
  engine_version           = "16.3"

  # Dev: no HA, no deletion protection, snapshots disabled.
  multi_az              = false
  deletion_protection   = false
  skip_final_snapshot   = true
  backup_retention_days = 1

  enhanced_monitoring_interval = 0
  performance_insights_enabled = false
}

# ── ElastiCache ───────────────────────────────────────────────────────────────

module "elasticache" {
  source = "../../modules/elasticache"

  project     = var.project
  environment = var.environment
  owner       = var.owner

  vpc_id                 = module.vpc.vpc_id
  private_subnet_ids     = module.vpc.private_subnet_ids
  node_security_group_id = module.eks.node_security_group_id

  node_type          = "cache.t3.micro"
  num_cache_clusters = 1 # Single node in dev — no failover.
  redis_engine_version = "7.1"

  automatic_failover_enabled = false
  multi_az_enabled           = false
  snapshot_retention_limit   = 0
  transit_encryption_enabled = true
  at_rest_encryption_enabled = true
}

# ── MSK ───────────────────────────────────────────────────────────────────────

module "msk" {
  source = "../../modules/msk"

  project     = var.project
  environment = var.environment
  owner       = var.owner

  vpc_id                 = module.vpc.vpc_id
  private_subnet_ids     = module.vpc.private_subnet_ids
  node_security_group_id = module.eks.node_security_group_id

  kafka_version             = "3.6.0"
  broker_instance_type      = "kafka.t3.small"
  broker_count              = 3 # Must be 3 even in dev for rack-aware replication.
  broker_ebs_volume_size_gb = 20

  enable_plaintext = true  # Allow plaintext in dev for easier local testing.
  enable_tls       = true
  log_retention_days = 7
}

# ── Networking ────────────────────────────────────────────────────────────────

module "networking" {
  source = "../../modules/networking"

  project     = var.project
  environment = var.environment
  owner       = var.owner
  vpc_id      = module.vpc.vpc_id

  # No ACM cert or Route53 records in dev.
  enable_acm_certificate    = false
  enable_ingress_dns_record = false
}

# ── Monitoring ────────────────────────────────────────────────────────────────

module "monitoring" {
  source = "../../modules/monitoring"

  project     = var.project
  environment = var.environment
  owner       = var.owner

  alert_email = var.alert_email

  rds_instance_id        = module.rds.db_instance_id
  elasticache_cluster_id = module.elasticache.replication_group_id
  msk_cluster_name       = module.msk.cluster_name

  app_log_retention_days = 7

  # AMP is not cost-effective in dev.
  enable_managed_prometheus = false
}
