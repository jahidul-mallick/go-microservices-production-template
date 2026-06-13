# Module: msk

Provisions an Amazon MSK (Managed Streaming for Apache Kafka) cluster for the platform event bus.

## What it creates

| Resource | Notes |
|---|---|
| MSK Cluster | 3 brokers across 3 AZs, KMS-encrypted |
| MSK Configuration | Custom server.properties (replication factor 3, min ISR 2) |
| Security Group | Ports 9092/9094 from EKS node SG only |
| KMS Key + Alias | Encryption at rest |
| CloudWatch Log Group | Broker logs with configurable retention |

## Kafka topics used by the platform

| Topic | Producers | Consumers |
|---|---|---|
| `platform.user.events` | user-service | audit-service, notification-service |
| `platform.audit.events` | all services | audit-service |
| `platform.notifications` | gateway | notification-service |

Topics are NOT managed by Terraform — use the `pkg/kafka` admin client or a dedicated Kafka provider (`Mongey/kafka`).

## MSK client configuration (Go)

```go
// pkg/kafka/producer.go uses franz-go; pass bootstrap brokers from Secrets Manager or env.
seeds := strings.Split(os.Getenv("KAFKA_BOOTSTRAP_BROKERS"), ",")
```

## Sizing guidance

| Environment | Broker type | Count | EBS |
|---|---|---|---|
| dev | kafka.t3.small | 3 | 20 GiB |
| staging | kafka.m5.large | 3 | 100 GiB |
| prod | kafka.m5.2xlarge | 3 | 500 GiB |

## Usage

```hcl
module "msk" {
  source = "../../modules/msk"

  project    = "goplatform"
  environment = "prod"

  vpc_id                 = module.vpc.vpc_id
  private_subnet_ids     = module.vpc.private_subnet_ids
  node_security_group_id = module.eks.node_security_group_id

  broker_instance_type      = "kafka.m5.2xlarge"
  broker_ebs_volume_size_gb = 500
  enable_plaintext          = false  # TLS only in prod
  enable_tls                = true
}
```
