# Module: elasticache

Provisions an Amazon ElastiCache Redis replication group with encryption, auth token, and private network access.

## What it creates

| Resource | Notes |
|---|---|
| ElastiCache Replication Group | Redis 7.x; configurable cluster mode |
| ElastiCache Subnet Group | Private subnets only |
| ElastiCache Parameter Group | redis7 family; keyspace notifications enabled |
| Security Group | Port 6379 from EKS node SG only |
| Secrets Manager Secret | JSON with auth_token, primary_endpoint, reader_endpoint |
| random_password | Auth token stored in Secrets Manager |

## Cluster mode vs Replication group

| Mode | Use case | Notes |
|---|---|---|
| `cluster_mode_enabled = false` | Session cache, rate limiting, small datasets | Single shard; use `num_cache_clusters` for replicas |
| `cluster_mode_enabled = true` | Large datasets, high write throughput | Multi-shard; MULTI/EXEC cross-slot limited |

## Redis usage in the platform

| Service | Key pattern | Purpose |
|---|---|---|
| user-service | `user:session:{id}` | Session tokens |
| gateway | `ratelimit:{ip}:{window}` | Token bucket rate limiting |
| notification-service | Pub/Sub channels | Real-time notification delivery |

## Usage

```hcl
module "elasticache" {
  source = "../../modules/elasticache"

  project    = "goplatform"
  environment = "prod"

  vpc_id                 = module.vpc.vpc_id
  private_subnet_ids     = module.vpc.private_subnet_ids
  node_security_group_id = module.eks.node_security_group_id

  node_type                  = "cache.r6g.large"
  num_cache_clusters         = 2   # primary + 1 replica
  automatic_failover_enabled = true
  multi_az_enabled           = true
}
```
