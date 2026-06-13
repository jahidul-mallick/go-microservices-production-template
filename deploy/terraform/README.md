# Terraform — go-microservices-production-template Platform Infrastructure

Production-grade IaC for deploying the Go microservices platform onto **AWS EKS**.
Designed to be extended to Azure AKS or GCP GKE without changing environment code.

## Directory layout

```
deploy/terraform/
├── .terraform-version          # Pinned Terraform version (1.9.5)
├── .tflint.hcl                 # TFLint configuration
├── README.md                   # This file
│
├── modules/                    # Reusable, cloud-agnostic-at-interface modules
│   ├── vpc/                    # VPC, subnets, NAT gateways, flow logs
│   ├── eks/                    # EKS cluster, node groups, OIDC, add-ons
│   ├── rds/                    # PostgreSQL RDS, KMS, Secrets Manager
│   ├── elasticache/            # Redis replication group, Secrets Manager
│   ├── msk/                    # Amazon MSK (Kafka), KMS, CloudWatch logs
│   ├── iam/                    # IRSA roles for in-cluster controllers + apps
│   ├── networking/             # ACM certificate, Route53 DNS records
│   └── monitoring/             # CloudWatch alarms, SNS, optional AMP
│
└── environments/               # Environment compositions (use modules above)
    ├── dev/                    # Dev: small, cheap, no HA
    ├── staging/                # Staging: prod-like topology, reduced sizing
    └── prod/                   # Prod: full HA, Multi-AZ, deletion protection
```

Each module contains:
- `main.tf` — resources
- `variables.tf` — inputs with types, descriptions, and defaults
- `outputs.tf` — outputs consumed by environments or other modules
- `versions.tf` — `terraform >= 1.6` + `aws ~> 5.0` pins
- `README.md` — design decisions, usage example, cost notes

Each environment contains:
- `main.tf` — module composition with environment-appropriate sizing
- `variables.tf`, `outputs.tf`, `terraform.tfvars` (example)
- `backend.tf` — S3 remote state + DynamoDB lock
- `versions.tf`, `providers.tf` — with `default_tags`
- `README.md` — apply workflow and cost estimate

## Prerequisites

| Tool | Version |
|---|---|
| Terraform | 1.9.5 (see `.terraform-version`) |
| AWS CLI | >= 2.x |
| kubectl | >= 1.30 |
| Helm | >= 3.x |
| TFLint | >= 0.50 |

## Remote state bootstrap

The S3 bucket and DynamoDB lock table are created **once per AWS account** and shared across all environments (isolated by the `key` prefix).

```bash
# Run once per account:
AWS_REGION=us-east-1

# Create S3 bucket with versioning + encryption
aws s3api create-bucket \
  --bucket goplatform-terraform-state \
  --region $AWS_REGION \
  --create-bucket-configuration LocationConstraint=$AWS_REGION

aws s3api put-bucket-versioning \
  --bucket goplatform-terraform-state \
  --versioning-configuration Status=Enabled

aws s3api put-bucket-encryption \
  --bucket goplatform-terraform-state \
  --server-side-encryption-configuration \
  '{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"aws:kms"}}]}'

aws s3api put-public-access-block \
  --bucket goplatform-terraform-state \
  --public-access-block-configuration "BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true"

# Create DynamoDB lock table
aws dynamodb create-table \
  --table-name goplatform-terraform-locks \
  --attribute-definitions AttributeName=LockID,AttributeType=S \
  --key-schema AttributeName=LockID,KeyType=HASH \
  --billing-mode PAY_PER_REQUEST \
  --region $AWS_REGION
```

## First apply (any environment)

```bash
cd deploy/terraform/environments/<env>

# Init with backend config
terraform init

# Plan
terraform plan -var-file=terraform.tfvars

# Apply in stages (EKS creates the OIDC provider used by the IAM module)
terraform apply -target=module.vpc -var-file=terraform.tfvars
terraform apply -target=module.eks -var-file=terraform.tfvars
terraform apply -var-file=terraform.tfvars
```

## Module/environment pattern

- **Modules** are cloud-service abstractions. They take inputs and return outputs.
  They MUST NOT reference other modules directly (no circular dependencies).
- **Environments** compose modules. They know about the specific cloud (AWS) and
  environment sizing. They wire module outputs to module inputs.

```
environment/prod/main.tf
  └── module "vpc"        outputs vpc_id, private_subnet_ids
  └── module "eks"        inputs vpc_id, private_subnet_ids; outputs oidc_provider_arn
  └── module "iam"        inputs oidc_provider_arn; outputs role ARNs
  └── module "rds"        inputs vpc_id, node_security_group_id; outputs secret_arn
  └── module "elasticache" ...
  └── module "msk"        ...
  └── module "networking" inputs vpc_id; outputs acm_certificate_arn
  └── module "monitoring" inputs rds_instance_id, ...; outputs sns_topic_arn
```

## Adding Azure AKS later

1. Create `modules/aks/` with the same interface (equivalent inputs/outputs) as `modules/eks/`.
2. Create `modules/azure-networking/` mirroring `modules/vpc/` outputs.
3. Create `environments/azure-prod/` using `provider "azurerm"` and composing the new modules.
4. Share modules like `monitoring/` by adding an `azurerm` provider block if needed,
   or keep cloud-specific monitoring separate.

Key principle: **environment files are the only cloud-specific code**. Module interfaces (variables/outputs) should be cloud-agnostic where possible so environments can be swapped.

## Adding GCP GKE later

Same pattern as Azure:
1. Create `modules/gke/` with equivalent interface.
2. Create `modules/gcp-networking/`.
3. Create `environments/gcp-prod/` using `provider "google"`.

## Linting

```bash
# From deploy/terraform/
tflint --init
tflint --recursive
```

## Security notes

- No hardcoded secrets — all credentials via `random_password` + Secrets Manager.
- KMS encryption on RDS, ElastiCache (at-rest), MSK, EKS secrets, and S3 state.
- IRSA scopes IAM permissions to individual pods (namespace + service account).
- VPC Flow Logs enabled by default for network visibility.
- EKS secrets encrypted at rest with a dedicated KMS key.
- RDS/Redis/MSK security groups allow access from EKS node SG only.
