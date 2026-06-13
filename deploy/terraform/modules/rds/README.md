# Module: rds

Provisions an Amazon RDS PostgreSQL instance with encryption, Secrets Manager credentials, enhanced monitoring, and a security group that only allows access from EKS nodes.

## What it creates

| Resource | Notes |
|---|---|
| RDS PostgreSQL instance | gp3 storage, KMS-encrypted, configurable multi-AZ |
| RDS Subnet Group | Private subnets only |
| DB Parameter Group | postgres16 family; logical replication + slow query log enabled |
| KMS Key + Alias | Custom key for storage and Secrets Manager encryption |
| Secrets Manager Secret | JSON with username, password, host, port, dbname, dsn |
| Security Group | Port 5432 from EKS node SG only |
| IAM Role (monitoring) | `AmazonRDSEnhancedMonitoringRole` — created when interval > 0 |

## Credential access pattern

Apps retrieve database credentials at startup via **External Secrets Operator**:

```yaml
apiVersion: external-secrets.io/v1beta1
kind: ExternalSecret
metadata:
  name: user-service-db
  namespace: platform
spec:
  secretStoreRef:
    name: aws-secrets-manager
    kind: ClusterSecretStore
  target:
    name: user-service-db
  data:
    - secretKey: DSN
      remoteRef:
        key: goplatform-prod/rds/postgres
        property: dsn
```

## Sizing guidance

| Environment | Instance class | Multi-AZ | Storage |
|---|---|---|---|
| dev | db.t3.micro | false | 20 GiB |
| staging | db.t3.small | false | 50 GiB |
| prod | db.r6g.large | true | 100 GiB |

## Logical replication

The parameter group enables `rds.logical_replication = 1` (requires reboot). This is needed by the **outbox relay** in `user-service` (uses Debezium-style logical replication for transactional outbox).

## Usage

```hcl
module "rds" {
  source = "../../modules/rds"

  project    = "goplatform"
  environment = "prod"

  vpc_id                 = module.vpc.vpc_id
  private_subnet_ids     = module.vpc.private_subnet_ids
  node_security_group_id = module.eks.node_security_group_id

  instance_class           = "db.r6g.large"
  multi_az                 = true
  deletion_protection      = true
  skip_final_snapshot      = false
  backup_retention_days    = 14
  performance_insights_enabled = true
}
```
