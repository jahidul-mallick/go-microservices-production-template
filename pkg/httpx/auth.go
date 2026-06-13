package httpx

import (
	"net/http"
	"strings"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/auth"
	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
)

// Authenticator validates the Bearer token and attaches the Principal to the
// context. It does NOT authorize — pair it with RequireRole/RequirePermission.
func Authenticator(v *auth.Verifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, err := bearerToken(r)
			if err != nil {
				Error(w, r, err)
				return
			}
			principal, err := v.Parse(raw)
			if err != nil {
				Error(w, r, err)
				return
			}
			ctx := auth.ContextWithPrincipal(r.Context(), principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole enforces that the authenticated principal holds the role.
func RequireRole(role string) func(http.Handler) http.Handler {
	return guard(func(p *auth.Principal) bool { return p.HasRole(role) },
		"missing required role: "+role)
}

// RequirePermission enforces that the principal holds the permission.
func RequirePermission(perm string) func(http.Handler) http.Handler {
	return guard(func(p *auth.Principal) bool { return p.HasPermission(perm) },
		"missing required permission: "+perm)
}

func guard(ok func(*auth.Principal) bool, denyMsg string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, present := auth.PrincipalFromContext(r.Context())
			if !present {
				Error(w, r, apperr.Unauthorized("authentication required"))
				return
			}
			if !ok(p) {
				Error(w, r, apperr.Forbidden(denyMsg))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func bearerToken(r *http.Request) (string, error) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", apperr.Unauthorized("missing Authorization header")
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(h, prefix) {
		return "", apperr.Unauthorized("Authorization header must be a Bearer token")
	}
	token := strings.TrimSpace(strings.TrimPrefix(h, prefix))
	if token == "" {
		return "", apperr.Unauthorized("empty bearer token")
	}
	return token, nil
}
