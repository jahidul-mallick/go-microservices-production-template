# Module: networking

Shared networking extras: ACM TLS certificate (DNS-validated) and Route53 DNS records for the platform ingress ALB.

## Security Group ownership map

To avoid confusion, all SGs live in the module that **owns** the resource they protect:

| Module | SGs created |
|---|---|
| `eks` | Cluster SG, EKS-managed node SG |
| `rds` | RDS SG (5432 from node SG) |
| `elasticache` | Redis SG (6379 from node SG) |
| `msk` | Kafka SG (9092/9094 from node SG) |
| `networking` | None — avoids dependency cycles |

## ACM Certificate workflow

1. Set `enable_acm_certificate = true` and provide `domain_name` + `route53_zone_id`.
2. Terraform creates the cert and the CNAME DNS validation records.
3. ACM validates automatically (usually < 5 minutes).
4. Pass `acm_certificate_arn` to the ALB Ingress annotation:
   ```yaml
   alb.ingress.kubernetes.io/certificate-arn: <arn>
   ```

## Route53 Ingress record

After the AWS LBC creates the ALB, get its DNS name and zone ID from the Service/Ingress status, then set:

```hcl
enable_ingress_dns_record = true
ingress_alb_dns_name      = "k8s-platform-xxxx.us-east-1.elb.amazonaws.com"
ingress_alb_zone_id       = "Z35SXDOTRQ7X7K"  # ALB hosted zone (region-dependent)
```

## Usage

```hcl
module "networking" {
  source = "../../modules/networking"

  project     = "goplatform"
  environment = "prod"
  vpc_id      = module.vpc.vpc_id

  enable_acm_certificate = true
  domain_name            = "platform.example.com"
  san_domains            = ["api.example.com", "*.platform.example.com"]
  route53_zone_id        = "Z1D633PJN98FT9"
}
```
