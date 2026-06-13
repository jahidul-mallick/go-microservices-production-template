package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/auth"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/httpx"
)

// Permissions used by the user API (RBAC). These would map to a role catalogue
// in a real IdP (e.g. "admin" grants users:write; "support" grants users:read).
const (
	PermRead  = "users:read"
	PermWrite = "users:write"
)

// RouterConfig configures the REST router.
type RouterConfig struct {
	Verifier    *auth.Verifier
	RateLimit   httpx.RateLimitConfig
	AuthEnabled bool // disable only for local demos; ALWAYS true in prod
}

// NewRouter assembles the public REST API: the standard middleware chain, then
// a versioned, authenticated, RBAC-guarded /api/v1/users surface.
func NewRouter(h *Handler, cfg RouterConfig) http.Handler {
	r := chi.NewRouter()

	for _, mw := range httpx.DefaultMiddleware() {
		r.Use(mw)
	}
	r.Use(httpx.RateLimit(cfg.RateLimit))

	r.Route("/api/v1/users", func(r chi.Router) {
		if cfg.AuthEnabled {
			r.Use(httpx.Authenticator(cfg.Verifier))
		}
		r.With(requirePerm(cfg, PermWrite)).Post("/", h.Create)
		r.With(requirePerm(cfg, PermRead)).Get("/", h.List)
		r.With(requirePerm(cfg, PermRead)).Get("/{id}", h.Get)
		r.With(requirePerm(cfg, PermWrite)).Patch("/{id}", h.Update)
		r.With(requirePerm(cfg, PermWrite)).Delete("/{id}", h.Delete)
	})

	return r
}

// requirePerm enforces an RBAC permission when auth is enabled; otherwise it is
// a pass-through (used only for local, tokenless demos).
func requirePerm(cfg RouterConfig, perm string) func(http.Handler) http.Handler {
	if !cfg.AuthEnabled {
		return func(next http.Handler) http.Handler { return next }
	}
	return httpx.RequirePermission(perm)
}
