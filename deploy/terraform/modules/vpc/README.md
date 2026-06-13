# Module: vpc

Provisions a production-grade VPC for the go-microservices-production-template platform.

## What it creates

| Resource | Count | Notes |
|---|---|---|
| VPC | 1 | DNS support + DNS hostnames enabled (required for EKS) |
| Public subnets | 3 | One per AZ; `kubernetes.io/role/elb = 1` tag for external ALBs |
| Private subnets | 3 | One per AZ; `kubernetes.io/role/internal-elb = 1` for internal ALBs |
| Internet Gateway | 1 | Attached to VPC |
| Elastic IPs | 1 or 3 | Depends on `single_nat_gateway` |
| NAT Gateways | 1 or 3 | 1 per AZ in prod; shared single in dev |
| Route Tables | 4 | 1 public shared + 3 private (one per AZ) |
| VPC Flow Logs | 1 | CloudWatch log group, opt-out via `enable_vpc_flow_logs = false` |

## Subnet tagging

Subnets carry two sets of EKS-relevant tags:

- `kubernetes.io/cluster/<cluster_name> = shared` — required for EKS node placement and subnet auto-discovery by the cloud-provider.
- `kubernetes.io/role/elb = 1` (public) / `kubernetes.io/role/internal-elb = 1` (private) — required by the AWS Load Balancer Controller to select subnets when creating ALBs/NLBs.

## NAT Gateway cost trade-off

| Mode | Monthly cost (approx) | Resilience |
|---|---|---|
| `single_nat_gateway = true` | ~$35 | Single AZ SPOF |
| `single_nat_gateway = false` | ~$105 | Fully AZ-resilient |

Use `single_nat_gateway = true` in **dev** and `false` in **staging/prod**.

## Usage

```hcl
module "vpc" {
  source = "../../modules/vpc"

  project     = "goplatform"
  environment = "prod"
  aws_region  = "us-east-1"
  cluster_name = "goplatform-prod"

  vpc_cidr             = "10.0.0.0/16"
  public_subnet_cidrs  = ["10.0.0.0/24", "10.0.1.0/24", "10.0.2.0/24"]
  private_subnet_cidrs = ["10.0.10.0/23", "10.0.12.0/23", "10.0.14.0/23"]

  single_nat_gateway = false  # HA: one NAT per AZ
}
```

## Outputs used by downstream modules

- `vpc_id` → passed to EKS, RDS, ElastiCache, MSK, networking modules
- `private_subnet_ids` → EKS node groups, RDS subnet group, ElastiCache subnet group, MSK
- `public_subnet_ids` → NAT GW placement (internal), future bastion or NLB
