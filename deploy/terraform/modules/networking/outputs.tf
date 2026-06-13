output "acm_certificate_arn" {
  description = "ARN of the ACM certificate. Empty string if enable_acm_certificate = false."
  value       = var.enable_acm_certificate ? aws_acm_certificate.platform[0].arn : ""
}

output "acm_certificate_status" {
  description = "Status of the ACM certificate (ISSUED when DNS validation completes)."
  value       = var.enable_acm_certificate ? aws_acm_certificate.platform[0].status : "N/A"
}

output "ingress_dns_fqdn" {
  description = "FQDN of the Route53 ingress record. Empty if enable_ingress_dns_record = false."
  value       = var.enable_ingress_dns_record && var.route53_zone_id != "" ? aws_route53_record.ingress[0].fqdn : ""
}
