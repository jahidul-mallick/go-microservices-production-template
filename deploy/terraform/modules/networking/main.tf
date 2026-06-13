# ─────────────────────────────────────────────────────────────────────────────
# Module: networking
# Purpose: Shared networking resources not covered by vpc/eks modules.
#          Specifically: ACM TLS certificate and Route53 DNS records for the
#          platform ingress.
#
# Security Group responsibilities:
#   • vpc module: VPC flow logs (IAM only, no SGs).
#   • eks module: cluster SG + node SG (EKS-managed).
#   • rds module: RDS SG (5432 from node SG).
#   • elasticache module: Redis SG (6379 from node SG).
#   • msk module: Kafka SG (9092/9094 from node SG).
#   • networking module: NO SGs — all data-tier SGs live in their own modules
#     to keep ownership clear and avoid dependency cycles.
#
# Design decisions:
#   • ACM certificate uses DNS validation (not email) — fully automated via
#     Route53 and does not require manual approval steps.
#   • Route53 record is an ALIAS (not CNAME) to the ALB — required for apex
#     domains and avoids the 60-second DNS TTL of CNAMEs.
#   • Both features are opt-in (enable_* = false by default) so this module
#     can be included even before a domain is registered.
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

# ── ACM Certificate ───────────────────────────────────────────────────────────

resource "aws_acm_certificate" "platform" {
  count = var.enable_acm_certificate ? 1 : 0

  domain_name               = var.domain_name
  subject_alternative_names = var.san_domains
  validation_method         = "DNS"

  # Always create a new certificate before destroying the old one during
  # replacement (e.g. domain change) to avoid downtime.
  lifecycle {
    create_before_destroy = true
  }

  tags = merge(local.common_tags, {
    Name = "${local.name_prefix}-acm-cert"
  })
}

# ── Route53 DNS Validation Records ───────────────────────────────────────────

resource "aws_route53_record" "cert_validation" {
  for_each = var.enable_acm_certificate && var.route53_zone_id != "" ? {
    for dvo in aws_acm_certificate.platform[0].domain_validation_options : dvo.domain_name => {
      name   = dvo.resource_record_name
      record = dvo.resource_record_value
      type   = dvo.resource_record_type
    }
  } : {}

  allow_overwrite = true
  name            = each.value.name
  records         = [each.value.record]
  ttl             = 60
  type            = each.value.type
  zone_id         = var.route53_zone_id
}

resource "aws_acm_certificate_validation" "platform" {
  count = var.enable_acm_certificate && var.route53_zone_id != "" ? 1 : 0

  certificate_arn         = aws_acm_certificate.platform[0].arn
  validation_record_fqdns = [for r in aws_route53_record.cert_validation : r.fqdn]
}

# ── Route53 Ingress ALB Record ────────────────────────────────────────────────

resource "aws_route53_record" "ingress" {
  count = var.enable_ingress_dns_record && var.route53_zone_id != "" ? 1 : 0

  zone_id = var.route53_zone_id
  name    = var.domain_name
  type    = "A"

  alias {
    name                   = var.ingress_alb_dns_name
    zone_id                = var.ingress_alb_zone_id
    evaluate_target_health = true
  }
}
