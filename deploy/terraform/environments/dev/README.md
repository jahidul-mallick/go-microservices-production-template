# Environment: dev

Smallest/cheapest configuration for development and integration testing.

## Key differences from prod

| Aspect | Dev | Prod |
|---|---|---|
| NAT gateways | 1 shared | 3 (one per AZ) |
| EKS nodes | 1 × t3.medium | 2+ × m5.xlarge |
| RDS | db.t3.micro, single-AZ | db.r6g.large, Multi-AZ |
| ElastiCache | cache.t3.micro, 1 node | cache.r6g.large, 2 nodes + failover |
| MSK brokers | kafka.t3.small × 3 | kafka.m5.2xlarge × 3 |
| Deletion protection | Off | On |
| Final snapshot | Off | On |
| ACM cert | Off | On |
| AMP | Off | On |

## Apply workflow

```bash
# 1. Bootstrap remote state (once per account, not per environment)
bash ../../scripts/bootstrap-state.sh

# 2. Initialise
terraform init

# 3. Review plan
terraform plan -var-file=terraform.tfvars

# 4. Apply (EKS first, then IRSA roles reference the OIDC provider)
terraform apply -target=module.vpc -target=module.eks -var-file=terraform.tfvars
terraform apply -var-file=terraform.tfvars

# 5. Configure kubectl
$(terraform output -raw kubeconfig_command)
```

## Destroy

```bash
# Remove EKS workloads (ALBs etc.) before destroying infra to avoid stuck resources.
kubectl delete ingress --all -n platform
terraform destroy -var-file=terraform.tfvars
```

## Cost estimate (us-east-1, approximate)

| Resource | Monthly |
|---|---|
| EKS control plane | $73 |
| 1 × t3.medium node | ~$30 |
| 1 × NAT gateway | ~$35 |
| db.t3.micro RDS | ~$15 |
| cache.t3.micro Redis | ~$12 |
| kafka.t3.small × 3 MSK | ~$75 |
| **Total** | **~$240** |
