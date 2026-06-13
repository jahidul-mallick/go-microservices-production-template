# Module: iam

Provisions IRSA (IAM Roles for Service Accounts) for all in-cluster AWS controllers and per-app service accounts.

## What it creates

| Role | Namespace/SA | Purpose |
|---|---|---|
| `external-secrets-role` | `external-secrets/external-secrets` | Read all platform secrets from Secrets Manager |
| `cluster-autoscaler-role` | `kube-system/cluster-autoscaler` | Scale EKS node groups for this cluster only |
| `aws-lb-controller-role` | `kube-system/aws-load-balancer-controller` | Create ALBs/NLBs from Ingress/Service annotations |
| `ebs-csi-driver-role` | `kube-system/ebs-csi-controller-sa` | Provision EBS volumes for PersistentVolumeClaims |
| `<app>-role` | Configurable per app | Read specific Secrets Manager secrets |

## IRSA trust policy pattern

Every role's trust policy restricts `sts:AssumeRoleWithWebIdentity` to exactly one `namespace:serviceaccount` combination:

```json
{
  "Condition": {
    "StringEquals": {
      "<oidc-url>:sub": "system:serviceaccount:<ns>:<sa>",
      "<oidc-url>:aud": "sts.amazonaws.com"
    }
  }
}
```

This prevents pods in other namespaces from assuming the role even if they share the same service account name.

## Annotating Kubernetes service accounts

After apply, annotate each service account with the role ARN:

```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: user-service
  namespace: platform
  annotations:
    eks.amazonaws.com/role-arn: arn:aws:iam::123456789012:role/goplatform-prod-user-service-role
```

Or with Helm values:

```yaml
serviceAccount:
  annotations:
    eks.amazonaws.com/role-arn: <output from Terraform>
```

## Adding a new app role

Add an entry to `app_irsa_configs` in the environment's `terraform.tfvars`:

```hcl
app_irsa_configs = {
  "audit-service" = {
    namespace       = "platform"
    service_account = "audit-service"
    secret_arns     = ["arn:aws:secretsmanager:us-east-1:123:secret:goplatform-prod/rds/postgres-*"]
  }
}
```

## Karpenter note

To use Karpenter instead of Cluster Autoscaler:

1. Remove `cluster_autoscaler_role_arn` output usage.
2. Add a Karpenter IRSA role with permissions documented at [karpenter.sh/docs](https://karpenter.sh/docs/getting-started/getting-started-with-karpenter/).
3. Create an `aws_iam_instance_profile` for Karpenter-launched nodes.
