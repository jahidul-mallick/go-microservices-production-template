# Jenkins Pipeline — Setup Guide

This document describes everything required to run the `Jenkinsfile` in a
production Jenkins instance.

---

## Required Jenkins Plugins

Install these plugins via **Manage Jenkins → Plugins → Available**:

| Plugin | Purpose |
|--------|---------|
| [Pipeline](https://plugins.jenkins.io/workflow-aggregator/) | Declarative / scripted pipeline support |
| [Git](https://plugins.jenkins.io/git/) | SCM checkout |
| [Docker Pipeline](https://plugins.jenkins.io/docker-workflow/) | `agent { docker }` and `docker.withRegistry` |
| [Docker Commons](https://plugins.jenkins.io/docker-commons/) | Shared Docker tool support |
| [Credentials Binding](https://plugins.jenkins.io/credentials-binding/) | `credentials()` DSL, `withCredentials` |
| [Credentials](https://plugins.jenkins.io/credentials/) | Credentials store |
| [AnsiColor](https://plugins.jenkins.io/ansicolor/) | `ansiColor('xterm')` coloured output |
| [Timestamper](https://plugins.jenkins.io/timestamper/) | `timestamps()` option |
| [HTML Publisher](https://plugins.jenkins.io/htmlpublisher/) | `publishHTML` for coverage reports |
| [Pipeline Utility Steps](https://plugins.jenkins.io/pipeline-utility-steps/) | `readFile`, `writeFile`, etc. |
| [Build Discarder](https://plugins.jenkins.io/build-discarder/) | `buildDiscarder(logRotator(...))` |
| [Kubernetes](https://plugins.jenkins.io/kubernetes/) | (Optional) `agent { kubernetes }` for pod-based agents |
| [Slack Notification](https://plugins.jenkins.io/slack/) | (Optional) Slack `slackSend` step |
| [Email Extension](https://plugins.jenkins.io/email-ext/) | (Optional) `emailext` failure notifications |

---

## Required Credentials

Configure these in **Manage Jenkins → Credentials → System → Global credentials**.

| Credential ID | Type | Description |
|---------------|------|-------------|
| `ghcr-credentials` | Username with password | GitHub Container Registry login. Username = GitHub username, Password = GitHub PAT with `write:packages` scope. |
| `kubeconfig-production` | Secret file | Full kubeconfig for the target Kubernetes cluster. Stored as a secret file. |
| `slack-webhook` | Secret text | Slack incoming webhook URL (only needed if Slack notifications are enabled). |

### Creating the GHCR PAT

1. GitHub → Settings → Developer settings → Personal access tokens → Fine-grained tokens.
2. Scopes required: `read:packages`, `write:packages`, `delete:packages` (for cleanup).
3. Store in Jenkins as `ghcr-credentials`.

---

## Agent Requirements

### Docker agent (current configuration)

The Jenkins node labelled `docker` must have:

- Docker Engine installed and the `jenkins` user added to the `docker` group.
- Internet access to pull images from Docker Hub, GHCR, and `golang:*-alpine`.
- At least 20 GB free disk space (Go module + build caches).

Named Docker volumes used for caching (created automatically on first run):

| Volume name | Contents |
|-------------|---------|
| `go-mod-cache` | Go module download cache (`/go/pkg/mod`) |
| `go-build-cache` | Go build cache (`/root/.cache/go-build`) |

### Kubernetes agent (alternative)

To switch to Kubernetes-based agents:

1. Install the **Kubernetes** plugin.
2. Replace the `agent { label 'docker' }` blocks with `agent { kubernetes { ... } }` pods.
3. Define a pod template with containers for `golang`, `golangci-lint`, `buf`, and `docker`.
4. Mount the Docker socket or use [Kaniko](https://github.com/GoogleContainerTools/kaniko) for image builds.

---

## Environment Variables

These are set in the `environment {}` block and can be overridden at the job level:

| Variable | Default | Description |
|----------|---------|-------------|
| `GO_VERSION` | `1.25` | Go toolchain version |
| `GOLANGCI_LINT_VER` | `v2` | golangci-lint major version |
| `BUF_VERSION` | `1.50.0` | buf CLI version |
| `TRIVY_VERSION` | `0.57.0` | Trivy scanner version |
| `COSIGN_VERSION` | `2.4.1` | cosign version |
| `SYFT_VERSION` | `1.19.0` | syft SBOM generator version |
| `REGISTRY` | `ghcr.io/jahidul-mallick` | Container registry prefix |

---

## Pipeline Stages Summary

| Stage | Runs on | Description |
|-------|---------|-------------|
| Checkout | All | Clone repo, compute `IMAGE_TAG` and `IS_RELEASE` |
| Lint | All | golangci-lint + go vet |
| Proto | All | buf lint |
| Unit Tests | All | `go test -race -short` + HTML coverage report |
| Integration Tests | `main` + tags | Postgres 16 + Redis 7 via Docker Compose; Kafka via testcontainers |
| Security Scan | All | govulncheck + Trivy filesystem scan (parallel) |
| Docker Build | All | Build all 4 service images (no push on feature branches) |
| Docker Push | `main` + tags | Push to GHCR; generate SBOMs on release tags |
| Deploy | `main` + tags | Helm upgrade; **manual approval required for production** |

---

## Branching & Release Model

- **Feature branches**: run through Docker Build; stop before push/deploy.
- **`main` branch**: full pipeline including push to GHCR and deploy to **staging**.
- **Tags `v*`**: full pipeline, push multi-arch images + `latest` tag, generate SBOMs, deploy to **production** (with manual input approval).

---

## Troubleshooting

**Docker permission denied**
```bash
sudo usermod -aG docker jenkins
sudo systemctl restart jenkins
```

**Trivy cache issues**
The Trivy cache volume `/tmp/trivy-cache` is mounted from the host. Ensure the Jenkins agent user has write access or change the volume path to a named Docker volume.

**Integration tests can't reach Postgres**
The integration test stage uses `--network host` so the Go binary can reach `localhost:5432`. This requires the Docker Engine to be running on the same host as the Jenkins agent (not inside a Kubernetes pod without host networking). When using Kubernetes agents, prefer service containers or testcontainers instead.

**Cosign keyless signing in Jenkins**
Keyless signing requires OIDC token exchange with Sigstore. In Jenkins this typically means configuring a service account with Workload Identity (GKE) or an OIDC provider. Uncomment the cosign block in the Jenkinsfile only after this is configured.
