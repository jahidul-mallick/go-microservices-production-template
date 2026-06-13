# ADR-0007: AWS EKS as the Runtime Platform

- **Status:** accepted
- **Date:** 2026-06-08
- **Deciders:** Platform engineering
- **Tags:** ops, infrastructure

## Context and Problem Statement

The platform needs a production runtime that supports many services, a service mesh (mTLS, traffic shifting, circuit breaking), HPA-based autoscaling, declarative deploys, and managed stateful dependencies (Postgres, Redis, Kafka). We must pick a compute/orchestration substrate on AWS that matches the local Kubernetes development model and avoids re-platforming as we grow.

## Decision Drivers

- Parity between local (`docker compose` / kind) and production (avoid divergent deployment models).
- First-class service mesh (Istio) support for mTLS, canary, circuit breaking.
- Portability / avoid deep proprietary lock-in to one cloud's bespoke runtime.
- Mature autoscaling, ecosystem, and IAM integration (IRSA).

## Considered Options

1. **Amazon EKS** (managed Kubernetes).
2. **Amazon ECS** (Fargate / EC2) — AWS-native container orchestration.
3. **Serverless** (Lambda + API Gateway + EventBridge).

## Decision Outcome

Chosen option: **EKS**.

- Terraform modules provision VPC, EKS, RDS PostgreSQL, ElastiCache Redis, MSK Kafka, IAM/IRSA, and monitoring (`deploy/terraform/modules/`), per-environment stacks in `deploy/terraform/environments/{dev,staging,prod}`.
- Workloads deploy via Helm (`deploy/helm/platform-service`) and/or Kustomize overlays (`deploy/k8s/overlays/`).
- Istio provides mTLS (`STRICT`), traffic shifting (canary/blue-green), and outlier-detection circuit breaking (`deploy/istio/`).
- Pods get least-privilege AWS access via **IRSA** (IAM Roles for Service Accounts).

### Consequences

**Positive**
- Identical Kubernetes model locally and in prod — the manifests, Helm charts, and mesh config are the artifacts of record everywhere.
- Full Istio feature set (mesh, mTLS, canary, breakers) without fighting the platform.
- Mature autoscaling (HPA + Cluster Autoscaler/Karpenter) and a huge ecosystem.
- Relative portability: the same charts run on any conformant Kubernetes if we ever leave AWS.

**Negative / Trade-offs**
- Kubernetes operational burden (upgrades, add-ons, node management) — higher than ECS/serverless.
- Control-plane + always-on node cost is higher than scale-to-zero serverless at low traffic.

**Neutral / Follow-ups**
- Node provisioning can later move to Karpenter for cost/bin-packing.
- For spiky, truly event-only workloads, individual consumers could be evaluated for serverless, but the mesh + stateful coupling favors keeping them on EKS.

## Pros and Cons of the Options

### EKS
- Good: local/prod parity, full mesh, portable, mature scaling.
- Bad: K8s ops overhead; baseline cost.

### ECS (Fargate/EC2)
- Good: simpler than K8s, AWS-managed, less to operate.
- Bad: weaker/divergent service-mesh story vs. Istio; AWS-specific constructs reduce portability and diverge from the local K8s dev model.

### Serverless (Lambda/API Gateway/EventBridge)
- Good: scale-to-zero, minimal ops, pay-per-use.
- Bad: poor fit for long-lived gRPC, Istio mesh, persistent Kafka consumers, and connection-pooled Postgres; cold starts; vendor lock-in; the architecture would have to be redesigned around it.

## Links

- Terraform: `deploy/terraform/`.
- Deployment diagram: [diagrams.md](../architecture/diagrams.md#deployment--aws--eks).
- Mesh decisions surfaced in [Kubernetes/Mesh diagrams](../architecture/diagrams.md#service-mesh--mtls--traffic).
- Scaling at each tier: [scalability.md](../system-design/scalability.md).
