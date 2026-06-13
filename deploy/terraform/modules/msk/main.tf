# ─────────────────────────────────────────────────────────────────────────────
# Module: msk
# Purpose: Amazon MSK (Managed Kafka) cluster for the platform event bus.
#
# Design decisions:
#   • 3 brokers across 3 AZs for HA and rack-aware replication.
#   • TLS listener (9094) enabled by default for in-transit encryption.
#   • Plaintext (9092) optionally enabled for dev convenience; disable in prod.
#   • Custom MSK configuration enforces replication factor 3, min ISR 2, and
#     disables auto-topic creation (topics managed by platform team / Terraform).
#   • KMS encryption for data at rest.
#   • CloudWatch log delivery for broker logs.
#   • Security group allows 9092+9094 from EKS node SG only.
#
# Topics (user.events, audit.events, etc.) are NOT managed here — use the
# kafka admin client in pkg/kafka or a separate Terraform kafka provider.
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

data "aws_region" "current" {}

# ── KMS Key for MSK ───────────────────────────────────────────────────────────

resource "aws_kms_key" "msk" {
  description             = "MSK encryption key for ${local.name_prefix}"
  deletion_window_in_days = 30
  enable_key_rotation     = true

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-msk-kms"
  })
}

resource "aws_kms_alias" "msk" {
  name          = "alias/${local.name_prefix}-msk"
  target_key_id = aws_kms_key.msk.key_id
}

# ── Security Group ────────────────────────────────────────────────────────────

resource "aws_security_group" "msk" {
  name        = "${local.name_prefix}-msk-sg"
  description = "Allow Kafka from EKS nodes only."
  vpc_id      = var.vpc_id

  dynamic "ingress" {
    for_each = var.enable_plaintext ? [1] : []
    content {
      description     = "Kafka plaintext from EKS nodes"
      from_port       = 9092
      to_port         = 9092
      protocol        = "tcp"
      security_groups = [var.node_security_group_id]
    }
  }

  dynamic "ingress" {
    for_each = var.enable_tls ? [1] : []
    content {
      description     = "Kafka TLS from EKS nodes"
      from_port       = 9094
      to_port         = 9094
      protocol        = "tcp"
      security_groups = [var.node_security_group_id]
    }
  }

  # ZooKeeper / inter-broker (self-referencing rule for internal broker communication).
  ingress {
    description = "Inter-broker communication"
    from_port   = 2181
    to_port     = 2181
    protocol    = "tcp"
    self        = true
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
    description = "Allow all outbound."
  }

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-msk-sg"
  })
}

# ── CloudWatch Log Group ──────────────────────────────────────────────────────

resource "aws_cloudwatch_log_group" "msk" {
  count             = var.cloudwatch_logs_enabled ? 1 : 0
  name              = "/aws/msk/${local.name_prefix}/broker"
  retention_in_days = var.log_retention_days

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-msk-logs"
  })
}

# ── MSK Custom Configuration ──────────────────────────────────────────────────

resource "aws_msk_configuration" "this" {
  name              = "${local.name_prefix}-msk-config"
  description       = "Custom Kafka configuration for ${local.name_prefix}"
  kafka_versions    = [var.kafka_version]
  server_properties = var.msk_config_properties
}

# ── MSK Cluster ───────────────────────────────────────────────────────────────

resource "aws_msk_cluster" "this" {
  cluster_name           = "${local.name_prefix}-kafka"
  kafka_version          = var.kafka_version
  number_of_broker_nodes = var.broker_count

  broker_node_group_info {
    instance_type  = var.broker_instance_type
    # Spread brokers across private subnets (one per AZ).
    client_subnets = slice(var.private_subnet_ids, 0, var.broker_count)
    storage_info {
      ebs_storage_info {
        volume_size = var.broker_ebs_volume_size_gb
      }
    }
    security_groups = [aws_security_group.msk.id]
  }

  configuration_info {
    arn      = aws_msk_configuration.this.arn
    revision = aws_msk_configuration.this.latest_revision
  }

  encryption_info {
    encryption_in_transit {
      client_broker = var.enable_tls ? (var.enable_plaintext ? "TLS_PLAINTEXT" : "TLS") : "PLAINTEXT"
      in_cluster    = true
    }
    encryption_at_rest_kms_key_arn = aws_kms_key.msk.arn
  }

  client_authentication {
    unauthenticated = var.enable_plaintext
  }

  # Enhanced monitoring for CloudWatch metrics.
  enhanced_monitoring = "PER_TOPIC_PER_BROKER"

  open_monitoring {
    prometheus {
      jmx_exporter {
        enabled_in_broker = true # Prometheus scraping from cluster-internal Prometheus.
      }
      node_exporter {
        enabled_in_broker = true
      }
    }
  }

  logging_info {
    broker_logs {
      cloudwatch_logs {
        enabled   = var.cloudwatch_logs_enabled
        log_group = var.cloudwatch_logs_enabled ? aws_cloudwatch_log_group.msk[0].name : null
      }
      firehose {
        enabled = false
      }
      s3 {
        enabled = false
      }
    }
  }

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-kafka"
  })
}
