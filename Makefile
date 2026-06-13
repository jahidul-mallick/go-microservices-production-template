# ============================================================================
#  go-microservices-production-template — developer & CI entrypoint
#  Run `make help` for the catalogue of targets.
# ============================================================================
SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help

# --- Metadata ----------------------------------------------------------------
MODULE      := github.com/jahidul-mallick/go-microservices-production-template
SERVICES    := user notification audit gateway
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT      ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_DATE  ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
REGISTRY    ?= ghcr.io/jahidul-mallick
LDFLAGS     := -s -w \
	-X '$(MODULE)/pkg/version.Version=$(VERSION)' \
	-X '$(MODULE)/pkg/version.Commit=$(COMMIT)' \
	-X '$(MODULE)/pkg/version.BuildDate=$(BUILD_DATE)'

GO          ?= go
GOBIN       := $(shell $(GO) env GOPATH)/bin

# --- Help --------------------------------------------------------------------
.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage: make \033[36m<target>\033[0m\n\n"} \
		/^[a-zA-Z0-9_.-]+:.*?##/ { printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2 } \
		/^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) }' $(MAKEFILE_LIST)

##@ Development
.PHONY: tidy
tidy: ## Sync go.mod / go.sum
	$(GO) mod tidy

.PHONY: fmt
fmt: ## Format code (gofumpt + goimports)
	$(GO) run mvdan.cc/gofumpt@latest -w .
	$(GO) run golang.org/x/tools/cmd/goimports@latest -w -local $(MODULE) .

.PHONY: generate
generate: ## Run go generate across the repo
	$(GO) generate ./...

.PHONY: run-user
run-user: ## Run the user-service locally (loads .env if present)
	$(GO) run ./services/user/cmd/server

##@ Quality
.PHONY: vet
vet: ## go vet
	$(GO) vet ./...

.PHONY: lint
lint: ## Run golangci-lint
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run ./...

.PHONY: test
test: ## Run unit tests with race detector + coverage
	$(GO) test -race -covermode=atomic -coverprofile=coverage.out -short ./...

.PHONY: test-integration
test-integration: ## Run integration tests (needs Docker; uses testcontainers)
	$(GO) test -race -tags=integration -count=1 ./...

.PHONY: cover
cover: test ## Open the HTML coverage report
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "open coverage.html"

.PHONY: bench
bench: ## Run benchmarks
	$(GO) test -run=^$$ -bench=. -benchmem ./...

##@ Security
.PHONY: vuln
vuln: ## Scan for known vulnerabilities (govulncheck)
	$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./...

.PHONY: sbom
sbom: ## Generate a CycloneDX SBOM (requires syft)
	syft dir:. -o cyclonedx-json=sbom.cdx.json

##@ Build
.PHONY: build
build: $(addprefix build-,$(SERVICES)) ## Build all service binaries into ./bin

.PHONY: build-%
build-%: ## Build a single service: make build-user
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/$* ./services/$*/cmd/server

##@ Protobuf
.PHONY: proto
proto: ## Generate Go from .proto (requires buf)
	cd api && buf generate

.PHONY: proto-lint
proto-lint: ## Lint protobuf definitions
	cd api && buf lint

##@ Containers
.PHONY: docker-build
docker-build: ## Build all service images (multi-stage)
	@for svc in $(SERVICES); do \
		echo ">> building $$svc"; \
		docker build -f deploy/docker/Dockerfile \
			--build-arg SERVICE=$$svc --build-arg VERSION=$(VERSION) \
			--build-arg COMMIT=$(COMMIT) --build-arg BUILD_DATE=$(BUILD_DATE) \
			-t $(REGISTRY)/$$svc:$(VERSION) -t $(REGISTRY)/$$svc:latest .; \
	done

.PHONY: up
up: ## Start the full local stack (app + datastores + observability)
	docker compose -f deploy/docker/docker-compose.yml up -d --build

.PHONY: down
down: ## Tear down the local stack (keep volumes)
	docker compose -f deploy/docker/docker-compose.yml down

.PHONY: nuke
nuke: ## Tear down the local stack AND delete volumes
	docker compose -f deploy/docker/docker-compose.yml down -v

.PHONY: logs
logs: ## Tail logs from the local stack
	docker compose -f deploy/docker/docker-compose.yml logs -f --tail=100

##@ Database
.PHONY: migrate-up
migrate-up: ## Apply user-service migrations (uses POSTGRES_DSN)
	$(GO) run ./services/user/cmd/server migrate up

.PHONY: migrate-down
migrate-down: ## Roll back the last user-service migration
	$(GO) run ./services/user/cmd/server migrate down

##@ CI meta-target
.PHONY: ci
ci: tidy vet lint test ## What CI runs on every PR
