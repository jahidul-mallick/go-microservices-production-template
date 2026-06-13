# ─────────────────────────────────────────────────────────────────────────────
# Environment: prod
#
# Full HA configuration:
#   • 3 NAT gateways (one per AZ) — no cross-AZ traffic, no SPOF.
#   • EKS: m5.xlarge on-demand + spot group; API endpoint restricted to VPN.
#   • RDS: db.r6g.large, Multi-AZ, deletion protection, final snapshot.
#   • ElastiCache: cache.r6g.large, 2 nodes, automatic failover, Multi-AZ.
#   • MSK: kafka.m5.2xlarge × 3, TLS only, 500 GiB EBS per broker.
#   • ACM certificate + Route53 ingress record.
#   • Amazon Managed Prometheus enabled for long-term metrics retention.
# ─────────────────────────────────────────────────────────────────────────────

locals {
  cluster_name = "${var.project}-prod"
}

module "vpc" {
  source = "../../modules/vpc"

  project     = var.project
  environment = var.environment
  owner       = var.owner
  aws_region  = var.aws_region
  cluster_name = local.cluster_name

  vpc_cidr             = "10.30.0.0/16"
  public_subnet_cidrs  = ["10.30.0.0/24", "10.30.1.0/24", "10.30.2.0/24"]
  private_subnet_cidrs = ["10.30.10.0/23", "10.30.12.0/23", "10.30.14.0/23"]

  # Prod: 3 NAT gateways for full AZ resilience.
  # Cost: ~$105/month vs ~$35 for single NAT.
  # Benefit: node traffic never leaves its AZ; resilient to AZ failure.
  single_nat_gateway = false

  enable_vpc_flow_logs    = true
  flow_log_retention_days = 90 # 90 days for compliance auditing.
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

  # Prod: m5.xlarge for headroom; min 2 across AZs for HA.
  ondemand_node_instance_types = ["m5.xlarge"]
  ondemand_node_min_size       = 2
  ondemand_node_max_size       = 10
  ondemand_node_desired_size   = 3
  ondemand_node_disk_size_gb   = 100

  # Spot group for non-critical batch and background workloads.
  enable_spot_node_group   = true
  spot_node_instance_types = ["m5.2xlarge", "m5a.2xlarge", "m5d.2xlarge", "m5n.2xlarge"]
  spot_node_min_size       = 0
  spot_node_max_size       = 10
  spot_node_desired_size   = 0

  # Restrict public API access to known CIDR (corporate VPN).
  cluster_endpoint_public_access       = true
  cluster_endpoint_public_access_cidrs = var.cluster_endpoint_public_access_cidrs

  control_plane_log_retention_days = 365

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

  instance_class           = "db.r6g.large"
  allocated_storage_gb     = 100
  max_allocated_storage_gb = 1000
  engine_version           = "16.3"

  # Prod: HA, deletion protection, final snapshot on destroy.
  # Multi-AZ doubles instance cost (~$200/month for r6g.large) but provides:
  #   - Automatic failover (~60s) to standby in another AZ.
  #   - Standby takes I/O for maintenance/patching.
  multi_az              = true
  deletion_protection   = true
  skip_final_snapshot   = false
  backup_retention_days = 14

  enhanced_monitoring_interval        = 60
  performance_insights_enabled        = true
  performance_insights_retention_days = 731 # 2 years (paid tier).
}

module "elasticache" {
  source = "../../modules/elasticache"

  project     = var.project
  environment = var.environment
  owner       = var.owner

  vpc_id                 = module.vpc.vpc_id
  private_subnet_ids     = module.vpc.private_subnet_ids
  node_security_group_id = module.eks.node_security_group_id

  node_type          = "cache.r6g.large"
  num_cache_clusters = 2 # Primary + 1 replica; set to 3 for higher read throughput.
  redis_engine_version = "7.1"

  automatic_failover_enabled = true
  multi_az_enabled           = true # Multi-AZ failover in prod.
  snapshot_retention_limit   = 7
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
  broker_instance_type      = "kafka.m5.2xlarge"
  broker_count              = 3
  broker_ebs_volume_size_gb = 500

  enable_plaintext   = false # TLS only in prod.
  enable_tls         = true
  log_retention_days = 90
}

module "networking" {
  source = "../../modules/networking"

  project     = var.project
  environment = var.environment
  owner       = var.owner
  vpc_id      = module.vpc.vpc_id

  enable_acm_certificate = true
  domain_name            = var.domain_name
  san_domains            = var.san_domains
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

  # Prod thresholds — tune after observing baseline metrics.
  rds_cpu_threshold_percent        = 75
  rds_connections_threshold        = 200
  rds_free_storage_threshold_bytes = 10737418240 # 10 GiB

  elasticache_cpu_threshold_percent = 70
  elasticache_evictions_threshold   = 50

  msk_disk_used_threshold_percent = 75

  app_log_retention_days    = 90
  enable_managed_prometheus = true # AMP for long-term metrics + cross-cluster querying.
}
