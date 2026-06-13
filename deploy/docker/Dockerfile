# syntax=docker/dockerfile:1.7
# ---------------------------------------------------------------------------
# Multi-stage, multi-service build. One Dockerfile builds any service:
#   docker build -f deploy/docker/Dockerfile --build-arg SERVICE=user -t user .
#
# Result: a tiny, non-root, static, distroless image (no shell, no package
# manager) — minimal attack surface, fast cold starts. Probes are handled by
# Kubernetes against the admin port (distroless has no curl by design).
# ---------------------------------------------------------------------------
ARG GO_VERSION=1.25

FROM golang:${GO_VERSION}-alpine AS build
ARG SERVICE
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown
ENV CGO_ENABLED=0 GOOS=linux
WORKDIR /src

RUN apk add --no-cache ca-certificates tzdata

# Cache deps separately from source for fast incremental builds.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    test -n "$SERVICE" || (echo "ERROR: --build-arg SERVICE=<name> is required" && exit 1) && \
    go build -trimpath \
      -ldflags="-s -w \
        -X github.com/jahidul-mallick/go-microservices-production-template/pkg/version.Version=${VERSION} \
        -X github.com/jahidul-mallick/go-microservices-production-template/pkg/version.Commit=${COMMIT} \
        -X github.com/jahidul-mallick/go-microservices-production-template/pkg/version.BuildDate=${BUILD_DATE}" \
      -o /out/app ./services/${SERVICE}/cmd/server

# ---------------------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot AS runtime
ARG SERVICE
ARG VERSION
ARG COMMIT

LABEL org.opencontainers.image.title="${SERVICE}" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.source="https://github.com/jahidul-mallick/go-microservices-production-template" \
      org.opencontainers.image.licenses="MIT"

COPY --from=build /out/app /app

# Non-root, read-only-rootfs friendly. Ports: HTTP / gRPC / admin.
USER nonroot:nonroot
EXPOSE 8080 9090 9091
ENTRYPOINT ["/app"]
