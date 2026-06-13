// Command server is the API Gateway: the single, hardened entry point to the
// platform. Responsibilities (edge concerns, kept OUT of domain services):
//
//   - TLS/term + routing to backend services (here: a reverse proxy to the
//     user-service REST surface; add gRPC/transcoding backends the same way).
//   - Cross-cutting middleware: correlation IDs, structured logs, metrics,
//     panic recovery, security headers, and per-client rate limiting.
//   - AuthN at the edge (JWT validation) — defense in depth with the services.
//   - A dev-only token endpoint so the stack is demoable without an external IdP.
//
// In production this sits behind NGINX Ingress + Istio; see deploy/.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/auth"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/config"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/health"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/httpx"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/log"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/run"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/telemetry"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/version"
)

func main() {
	if err := realMain(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

func realMain() error {
	_ = config.LoadDotEnv(".env")

	serviceName := config.String("SERVICE_NAME", "api-gateway")
	env := config.String("ENVIRONMENT", "development")
	httpPort := config.Int("HTTP_PORT", 8000)
	adminPort := config.Int("ADMIN_PORT", 9091)
	userServiceURL := config.String("USER_SERVICE_URL", "http://localhost:8080")
	authEnabled := config.Bool("AUTH_ENABLED", true)

	logger := log.New(log.Config{
		Level: config.String("LOG_LEVEL", "info"), Format: config.String("LOG_FORMAT", "json"),
		Service: serviceName, Version: config.String("VERSION", "dev"), Env: env,
	})
	ctx := log.WithContext(context.Background(), logger)
	logger.Info("booting gateway", "build", version.Get().String(), "upstream", userServiceURL)

	shutdownTracing, err := telemetry.Init(ctx, telemetry.Config{
		ServiceName: serviceName, ServiceVersion: config.String("VERSION", "dev"),
		Namespace: config.String("OTEL_SERVICE_NAMESPACE", "platform"), Environment: env,
		Endpoint:     config.String("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4317"),
		Insecure:     config.Bool("OTEL_EXPORTER_OTLP_INSECURE", true),
		SamplerRatio: config.Float("OTEL_TRACES_SAMPLER_RATIO", 1.0),
		Enabled:      config.Bool("OTEL_ENABLED", true),
	})
	if err != nil {
		return fmt.Errorf("init telemetry: %w", err)
	}
	defer func() { _ = shutdownTracing(context.Background()) }()

	upstream, err := url.Parse(userServiceURL)
	if err != nil {
		return fmt.Errorf("invalid USER_SERVICE_URL: %w", err)
	}

	verifier := auth.NewVerifier(auth.VerifierConfig{
		SigningKey: config.String("JWT_SIGNING_KEY", "dev-only-insecure-change-me-please-32-bytes"),
		Issuer:     config.String("JWT_ISSUER", "https://auth.platform.local"),
		Audience:   config.String("JWT_AUDIENCE", "platform"),
		Leeway:     30 * time.Second,
	})
	issuer := auth.NewIssuer(auth.IssuerConfig{
		SigningKey: config.String("JWT_SIGNING_KEY", "dev-only-insecure-change-me-please-32-bytes"),
		Issuer:     config.String("JWT_ISSUER", "https://auth.platform.local"),
		Audience:   config.String("JWT_AUDIENCE", "platform"),
		TTL:        config.Duration("JWT_ACCESS_TTL", 15*time.Minute),
	})

	router := buildRouter(routerDeps{
		upstream:    upstream,
		verifier:    verifier,
		issuer:      issuer,
		authEnabled: authEnabled,
		env:         env,
		rps:         config.Float("RATE_LIMIT_RPS", 200),
		burst:       config.Int("RATE_LIMIT_BURST", 400),
	})

	apiServer := httpx.NewServer(httpx.ServerConfig{
		Addr:         fmt.Sprintf(":%d", httpPort),
		ReadTimeout:  config.Duration("HTTP_READ_TIMEOUT", 5*time.Second),
		WriteTimeout: config.Duration("HTTP_WRITE_TIMEOUT", 30*time.Second),
		IdleTimeout:  config.Duration("HTTP_IDLE_TIMEOUT", 120*time.Second),
	}, router)

	checker := health.New(2 * time.Second)
	checker.AddReadiness("user-service", upstreamCheck(upstream))
	adminServer := &http.Server{Addr: fmt.Sprintf(":%d", adminPort), Handler: httpx.AdminMux(checker), ReadHeaderTimeout: 5 * time.Second}

	return run.Run(
		ctx, config.Duration("SHUTDOWN_TIMEOUT", 20*time.Second),
		httpServerComponent("http-api", apiServer, checker),
		httpServerComponent("admin", adminServer, nil),
	)
}

type routerDeps struct {
	upstream    *url.URL
	verifier    *auth.Verifier
	issuer      *auth.Issuer
	authEnabled bool
	env         string
	rps         float64
	burst       int
}

func buildRouter(d routerDeps) http.Handler {
	proxy := httputil.NewSingleHostReverseProxy(d.upstream)
	// Preserve the platform correlation header end-to-end.
	origDirector := proxy.Director
	proxy.Director = func(r *http.Request) {
		origDirector(r)
		r.Host = d.upstream.Host
		if id := httpx.RequestIDFromContext(r.Context()); id != "" {
			r.Header.Set(httpx.RequestIDHeader, id)
		}
	}

	r := chi.NewRouter()
	for _, mw := range httpx.DefaultMiddleware() {
		r.Use(mw)
	}
	r.Use(httpx.RateLimit(httpx.RateLimitConfig{RPS: d.rps, Burst: d.burst}))

	// Dev-only token minting (never expose in production).
	if d.env != "production" {
		r.Post("/auth/token", devTokenHandler(d.issuer))
	}

	// Proxy the user API; validate JWT at the edge when enabled.
	r.Route("/api/v1/users", func(r chi.Router) {
		if d.authEnabled {
			r.Use(httpx.Authenticator(d.verifier))
		}
		r.Handle("/*", proxy)
		r.Handle("/", proxy)
	})

	return r
}

func devTokenHandler(issuer *auth.Issuer) http.HandlerFunc {
	type req struct {
		Subject     string   `json:"subject"`
		Email       string   `json:"email"`
		Roles       []string `json:"roles"`
		Permissions []string `json:"permissions"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		body := req{Subject: "dev-user", Email: "dev@example.com", Roles: []string{"admin"}, Permissions: []string{"users:read", "users:write"}}
		_ = httpx.DecodeJSON(r, &body) // best-effort; defaults if empty/invalid
		token, err := issuer.Mint(body.Subject, body.Email, body.Roles, body.Permissions)
		if err != nil {
			httpx.Error(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"access_token": token, "token_type": "Bearer"})
	}
}

func upstreamCheck(u *url.URL) func(context.Context) error {
	client := &http.Client{Timeout: 2 * time.Second}
	return func(ctx context.Context) error {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u.String()+"/api/v1/users?page_size=1", nil)
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		return nil // any HTTP response means the upstream is reachable
	}
}

func httpServerComponent(name string, srv *http.Server, checker *health.Checker) run.Component {
	return run.Component{
		Name: name,
		Start: func(context.Context) error {
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		},
		Stop: func(ctx context.Context) error {
			if checker != nil {
				checker.SetShuttingDown()
			}
			return srv.Shutdown(ctx)
		},
	}
}
