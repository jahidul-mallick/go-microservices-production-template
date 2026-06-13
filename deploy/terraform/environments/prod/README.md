# Environment: prod

Full HA production configuration for the go-microservices-production-template platform.

## Architecture

```
                          ┌──────────────────────────────────────────────────┐
                          │  VPC 10.30.0.0/16  (us-east-1)                  │
                          │                                                  │
  Internet ──── IGW ─────►│  Public subnets (×3 AZs)                        │
                          │  NAT-a  NAT-b  NAT-c  (1 per AZ)               │
                          │     ↓      ↓      ↓                              │
                          │  Private subnets (×3 AZs)                       │
                          │  ┌──────────┐  ┌──────────┐  ┌──────────────┐  │
                          │  │ EKS Nodes│  │ RDS Multi│  │ MSK 3-broker │  │
                          │  │ m5.xlarge│  │   -AZ    │  │  kafka.m5.2x │  │
                          │  └──────────┘  └──────────┘  └──────────────┘  │
                          │  ┌──────────┐                                   │
                          │  │Redis r6g │  (primary + replica, Multi-AZ)    │
                          │  └──────────┘                                   │
                          └──────────────────────────────────────────────────┘
```

## Pre-apply checklist

- [ ] Set `cluster_endpoint_public_access_cidrs` to your VPN egress IPs
- [ ] Set real `domain_name` and `route53_zone_id`
- [ ] Set real `alert_email`
- [ ] Bootstrap S3 state bucket and DynamoDB lock table
- [ ] Review IAM permissions for the Terraform executor role

## Apply workflow

```bash
# 1. Ensure remote state backend exists
bash ../../scripts/bootstrap-state.sh

# 2. Initialise
terraform init

# 3. Plan and review carefully
terraform plan -var-file=terraform.tfvars -out=prod.tfplan

# 4. Apply in stages (EKS creates OIDC provider used by IAM module)
terraform apply -target=module.vpc -var-file=terraform.tfvars
terraform apply -target=module.eks -var-file=terraform.tfvars
terraform apply -var-file=terraform.tfvars

# 5. Configure kubectl
$(terraform output -raw kubeconfig_command)

# 6. Deploy in-cluster controllers
helm upgrade --install aws-load-balancer-controller eks/aws-load-balancer-controller \
  -n kube-system \
  --set clusterName=$(terraform output -raw cluster_name) \
  --set serviceAccount.annotations."eks\.amazonaws\.com/role-arn"=$(terraform output -raw aws_lb_controller_role_arn)

helm upgrade --install external-secrets external-secrets/external-secrets \
  -n external-secrets --create-namespace \
  --set serviceAccount.annotations."eks\.amazonaws\.com/role-arn"=$(terraform output -raw external_secrets_role_arn)

helm upgrade --install cluster-autoscaler autoscaler/cluster-autoscaler \
  -n kube-system \
  --set autoDiscovery.clusterName=$(terraform output -raw cluster_name) \
  --set awsRegion=us-east-1 \
  --set rbac.serviceAccount.annotations."eks\.amazonaws\.com/role-arn"=$(terraform output -raw cluster_autoscaler_role_arn)

# 7. Update app_irsa_configs with real secret ARNs from outputs, then re-apply
terraform apply -var-file=terraform.tfvars
```

## Destroying prod (DANGEROUS)

```bash
# Remove all Kubernetes LoadBalancer services first to deprovision ALBs.
kubectl delete svc --all -n platform
kubectl delete ingress --all -n platform

# Wait for ALBs to deregister, then:
# Temporarily disable deletion protection in terraform.tfvars:
#   deletion_protection = false
terraform apply -var-file=terraform.tfvars

# Then destroy
terraform destroy -var-file=terraform.tfvars
```

## Cost estimate (us-east-1, approximate)

| Resource | Monthly |
|---|---|
| EKS control plane | $73 |
| 3 × m5.xlarge nodes | ~$450 |
| 3 × NAT gateways | ~$105 |
| db.r6g.large RDS Multi-AZ | ~$400 |
| cache.r6g.large × 2 Redis | ~$400 |
| kafka.m5.2xlarge × 3 MSK | ~$700 |
| AMP (estimated 100M samples) | ~$90 |
| **Total** | **~$2,200** |

Costs vary significantly with data transfer and actual Kafka/Redis usage.
