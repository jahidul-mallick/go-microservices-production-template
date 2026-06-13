# Environment: staging

Production-like configuration for pre-release validation. Mirrors prod topology with cost compromises.

## Key differences from prod

| Aspect | Staging | Prod |
|---|---|---|
| NAT gateways | 1 shared | 3 (one per AZ) |
| RDS | db.t3.small, single-AZ | db.r6g.large, Multi-AZ |
| ElastiCache | cache.t3.small, 2 nodes | cache.r6g.large, 2+ nodes + Multi-AZ |
| MSK | kafka.m5.large × 3 | kafka.m5.2xlarge × 3 |
| Deletion protection | Off | On |
| AMP | Off | On |

## Apply workflow

```bash
# 1. Initialise
terraform init

# 2. Plan
terraform plan -var-file=terraform.tfvars

# 3. Apply (stage EKS first to create OIDC provider)
terraform apply -target=module.vpc -target=module.eks -var-file=terraform.tfvars
terraform apply -var-file=terraform.tfvars

# 4. Configure kubectl
$(terraform output -raw kubeconfig_command)

# 5. Deploy in-cluster controllers (External Secrets, LBC, CA) via Helm
helm upgrade --install external-secrets external-secrets/external-secrets \
  --namespace external-secrets --create-namespace \
  --set serviceAccount.annotations."eks\.amazonaws\.com/role-arn"=$(terraform output -raw external_secrets_role_arn)
```

## Cost estimate (us-east-1, approximate)

| Resource | Monthly |
|---|---|
| EKS control plane | $73 |
| 2 × t3.large nodes | ~$120 |
| 1 × NAT gateway | ~$35 |
| db.t3.small RDS | ~$25 |
| cache.t3.small × 2 Redis | ~$50 |
| kafka.m5.large × 3 MSK | ~$200 |
| **Total** | **~$500** |
