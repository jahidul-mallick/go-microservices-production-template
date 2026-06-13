# ─────────────────────────────────────────────────────────────────────────────
# Environment: staging
#
# Philosophy: mirrors prod sizing closely enough to validate behaviour, but
# with some cost compromises:
#   • Single NAT gateway (acceptable for staging downtime risk).
#   • RDS single-AZ but with backup enabled.
#   • ElastiCache 2 nodes (primary + 1 replica) with automatic failover.
#   • MSK same topology as prod (3 brokers) but smaller instance type.
#   • Spot node group enabled for batch workloads.
#   • ACM cert and Route53 record enabled if domain_name is provided.
# ─────────────────────────────────────────────────────────────────────────────

locals {
  cluster_name = "${var.project}-staging"
}

module "vpc" {
  source = "../../modules/vpc"

  project     = var.project
  environment = var.environment
  owner       = var.owner
  aws_region  = var.aws_region
  cluster_name = local.cluster_name

  vpc_cidr             = "10.20.0.0/16"
  public_subnet_cidrs  = ["10.20.0.0/24", "10.20.1.0/24", "10.20.2.0/24"]
  private_subnet_cidrs = ["10.20.10.0/23", "10.20.12.0/23", "10.20.14.0/23"]

  single_nat_gateway      = true # Cost: single NAT for staging.
  enable_vpc_flow_logs    = true
  flow_log_retention_days = 14
}

module "iam" {
  source = "../../modules/iam"

  project     = var.project
  environment = var.environment
  owner       = var.owner

  oidc_provider_arn = module.eks.oidc_provider_arn
  oidc_provider_url = module.eks.oidc_provider_url
  cluster_name      = local.cluster_name

  app_irsa_configs = var.app_irsa_configs
}

module "eks" {
  source = "../../modules/eks"

  project     = var.project
  environment = var.environment
  owner       = var.owner
  cluster_name = local.cluster_name

  vpc_id             = module.vpc.vpc_id
  private_subnet_ids = module.vpc.private_subnet_ids

  kubernetes_version = "1.30"

  ondemand_node_instance_types = ["t3.large"]
  ondemand_node_min_size       = 1
  ondemand_node_max_size       = 5
  ondemand_node_desired_size   = 2
  ondemand_node_disk_size_gb   = 50

  enable_spot_node_group   = true
  spot_node_instance_types = ["m5.large", "m5a.large", "m5d.large"]
  spot_node_min_size       = 0
  spot_node_max_size       = 5
  spot_node_desired_size   = 0

  cluster_endpoint_public_access       = true
  cluster_endpoint_public_access_cidrs = ["0.0.0.0/0"] # Tighten to VPN CIDR in staging.

  control_plane_log_retention_days = 30

  ebs_csi_driver_role_arn = module.iam.ebs_csi_driver_role_arn
}

module "rds" {
  source = "../../modules/rds"

  project     = var.project
  environment = var.environment
  owner       = var.owner

  vpc_id                 = module.vpc.vpc_id
  private_subnet_ids     = module.vpc.private_subnet_ids
  node_security_group_id = module.eks.node_security_group_id

  instance_class           = "db.t3.small"
  allocated_storage_gb     = 50
  max_allocated_storage_gb = 200
  engine_version           = "16.3"

  multi_az              = false # Single-AZ in staging; enable for prod-parity testing.
  deletion_protection   = false
  skip_final_snapshot   = true
  backup_retention_days = 7

  enhanced_monitoring_interval = 60
  performance_insights_enabled = true
}

module "elasticache" {
  source = "../../modules/elasticache"

  project     = var.project
  environment = var.environment
  owner       = var.owner

  vpc_id                 = module.vpc.vpc_id
  private_subnet_ids     = module.vpc.private_subnet_ids
  node_security_group_id = module.eks.node_security_group_id

  node_type          = "cache.t3.small"
  num_cache_clusters = 2 # Primary + 1 replica.
  redis_engine_version = "7.1"

  automatic_failover_enabled = true
  multi_az_enabled           = false # Single-AZ failover in staging.
  snapshot_retention_limit   = 1
  transit_encryption_enabled = true
  at_rest_encryption_enabled = true
}

module "msk" {
  source = "../../modules/msk"

  project     = var.project
  environment = var.environment
  owner       = var.owner

  vpc_id                 = module.vpc.vpc_id
  private_subnet_ids     = module.vpc.private_subnet_ids
  node_security_group_id = module.eks.node_security_group_id

  kafka_version             = "3.6.0"
  broker_instance_type      = "kafka.m5.large"
  broker_count              = 3
  broker_ebs_volume_size_gb = 100

  enable_plaintext   = false # TLS only in staging.
  enable_tls         = true
  log_retention_days = 14
}

module "networking" {
  source = "../../modules/networking"

  project     = var.project
  environment = var.environment
  owner       = var.owner
  vpc_id      = module.vpc.vpc_id

  enable_acm_certificate = var.domain_name != ""
  domain_name            = var.domain_name
  route53_zone_id        = var.route53_zone_id
}

module "monitoring" {
  source = "../../modules/monitoring"

  project     = var.project
  environment = var.environment
  owner       = var.owner

  alert_email = var.alert_email

  rds_instance_id        = module.rds.db_instance_id
  elasticache_cluster_id = module.elasticache.replication_group_id
  msk_cluster_name       = module.msk.cluster_name

  app_log_retention_days = 14
  enable_managed_prometheus = false
}
