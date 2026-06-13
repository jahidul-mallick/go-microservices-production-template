# Module: eks

Provisions an Amazon EKS cluster with managed node groups, OIDC provider for IRSA, and core add-ons.

## What it creates

| Resource | Notes |
|---|---|
| EKS Cluster | Version-pinned; control-plane logging enabled |
| KMS Key | Encrypts Kubernetes Secrets at rest |
| CloudWatch Log Group | Control-plane logs with configurable retention |
| IAM Role — Cluster | `AmazonEKSClusterPolicy` + `AmazonEKSVPCResourceController` |
| IAM Role — Nodes | Worker + CNI + ECR + SSM policies |
| Security Group — Cluster | Additional SG referenced by RDS/ElastiCache/MSK ingress rules |
| On-demand Node Group | Managed; lifecycle ignores CA-driven desired_size changes |
| Spot Node Group | Optional; tainted `spot=true:NoSchedule` |
| OIDC Provider | Enables IRSA for pod-level IAM credentials |
| EKS Add-ons | `vpc-cni`, `coredns`, `kube-proxy`, `aws-ebs-csi-driver` |

## Node group sizing guidance

| Environment | On-demand type | Min/Desired/Max | Spot? |
|---|---|---|---|
| dev | t3.medium | 1/1/3 | No |
| staging | t3.large | 1/2/5 | Optional |
| prod | m5.xlarge | 2/3/10 | Yes (batch workloads) |

## IRSA (IAM Roles for Service Accounts)

After apply, pass `oidc_provider_arn` and `oidc_provider_url` to the `iam` module to generate IRSA trust policies for in-cluster controllers.

## Cluster Autoscaler vs Karpenter

This module supports **Cluster Autoscaler** via the `k8s.io/cluster-autoscaler/*` tags on node groups.

To use **Karpenter** instead:
1. Remove CA tags from node groups.
2. Create a Karpenter IRSA role in the `iam` module.
3. Deploy Karpenter via Helm with the cluster endpoint and OIDC provider.
4. Define `Provisioner`/`NodePool` custom resources for node selection.

## Usage

```hcl
module "eks" {
  source = "../../modules/eks"

  project     = "goplatform"
  environment = "prod"
  cluster_name = "goplatform-prod"

  vpc_id             = module.vpc.vpc_id
  private_subnet_ids = module.vpc.private_subnet_ids

  kubernetes_version           = "1.30"
  ondemand_node_instance_types = ["m5.xlarge"]
  ondemand_node_min_size       = 2
  ondemand_node_max_size       = 10
  ondemand_node_desired_size   = 3

  enable_spot_node_group = true
  ebs_csi_driver_role_arn = module.iam.ebs_csi_driver_role_arn
}
```

## Access the cluster

```bash
aws eks update-kubeconfig --region us-east-1 --name goplatform-prod
kubectl get nodes
```
