package httpx

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// ServerConfig holds the timeouts that protect the server from slow-loris and
// resource-exhaustion attacks. Never run an http.Server with zero timeouts.
type ServerConfig struct {
	Addr              string
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ReadHeaderTimeout time.Duration
}

// NewServer builds a hardened *http.Server, wrapping the handler with OTel HTTP
// instrumentation so every request is a span with standard semconv attributes.
func NewServer(cfg ServerConfig, h http.Handler) *http.Server {
	if cfg.ReadHeaderTimeout <= 0 {
		cfg.ReadHeaderTimeout = 5 * time.Second
	}
	instrumented := otelhttp.NewHandler(
		h, "http.server",
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
				return r.Method + " " + rc.RoutePattern()
			}
			return r.Method + " " + r.URL.Path
		}),
	)
	return &http.Server{
		Addr:              cfg.Addr,
		Handler:           instrumented,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
	}
}

// DefaultMiddleware returns the standard inbound chain in the correct order:
// correlation ID first (so everything downstream can log it), then recovery,
// security headers, metrics, and structured access logging.
//
// AuthN/AuthZ and rate limiting are applied per-route by the service, not here,
// because public endpoints (health) must bypass them.
func DefaultMiddleware() []func(http.Handler) http.Handler {
	return []func(http.Handler) http.Handler{
		RequestID,
		Recoverer,
		SecurityHeaders,
		Metrics,
		Logger,
	}
}
