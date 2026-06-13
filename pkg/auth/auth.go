// Package auth implements stateless authentication (JWT bearer tokens) and
// coarse authorization (RBAC over role/permission claims).
//
// AuthN here is HMAC (HS256) for a self-contained template, but the Verifier is
// structured so swapping to RS256/ES256 + a JWKS endpoint (OIDC: Auth0, Cognito,
// Keycloak, Google) is a localized change — see VerifierConfig.KeyFunc.
// AuthZ is intentionally simple and synchronous; richer policy belongs in an
// OPA/Cedar sidecar (documented as future work).
package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
)

// Claims is the platform JWT payload. Roles/Permissions drive RBAC.
type Claims struct {
	jwt.RegisteredClaims
	Roles       []string `json:"roles,omitempty"`
	Permissions []string `json:"perms,omitempty"`
	Email       string   `json:"email,omitempty"`
}

// Principal is the authenticated caller derived from a verified token.
type Principal struct {
	Subject     string
	Email       string
	Roles       []string
	Permissions []string
	rolesSet    map[string]struct{}
	permsSet    map[string]struct{}
}

// HasRole reports whether the principal holds the given role.
func (p *Principal) HasRole(role string) bool {
	_, ok := p.rolesSet[role]
	return ok
}

// HasPermission reports whether the principal holds the given permission.
func (p *Principal) HasPermission(perm string) bool {
	_, ok := p.permsSet[perm]
	return ok
}

// VerifierConfig configures token verification.
type VerifierConfig struct {
	SigningKey string        // HS256 secret (dev/self-contained mode)
	Issuer     string        // expected "iss"
	Audience   string        // expected "aud"
	Leeway     time.Duration // clock-skew tolerance
	// KeyFunc, when set, overrides HS256 verification — wire a JWKS-backed
	// resolver here to go full OIDC/RS256 without touching call sites.
	KeyFunc jwt.Keyfunc
}

// Verifier validates and parses bearer tokens into Principals.
type Verifier struct {
	cfg    VerifierConfig
	parser *jwt.Parser
	keyfn  jwt.Keyfunc
}

// NewVerifier builds a Verifier. With no KeyFunc it defaults to HS256 using
// SigningKey and enforces alg pinning to prevent the classic "alg=none" and
// algorithm-confusion attacks.
func NewVerifier(cfg VerifierConfig) *Verifier {
	keyfn := cfg.KeyFunc
	if keyfn == nil {
		secret := []byte(cfg.SigningKey)
		keyfn = func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return secret, nil
		}
	}

	parserOpts := []jwt.ParserOption{
		jwt.WithValidMethods([]string{"HS256", "RS256", "ES256"}),
		jwt.WithLeeway(cfg.Leeway),
		jwt.WithExpirationRequired(),
	}
	if cfg.Issuer != "" {
		parserOpts = append(parserOpts, jwt.WithIssuer(cfg.Issuer))
	}
	if cfg.Audience != "" {
		parserOpts = append(parserOpts, jwt.WithAudience(cfg.Audience))
	}

	return &Verifier{cfg: cfg, parser: jwt.NewParser(parserOpts...), keyfn: keyfn}
}

// Parse verifies the raw token and returns the Principal, or a typed
// CodeUnauthorized error on any failure.
func (v *Verifier) Parse(raw string) (*Principal, error) {
	claims := &Claims{}
	token, err := v.parser.ParseWithClaims(raw, claims, v.keyfn)
	if err != nil || !token.Valid {
		return nil, apperr.Wrap(err, apperr.CodeUnauthorized, "invalid or expired token")
	}
	p := &Principal{
		Subject:     claims.Subject,
		Email:       claims.Email,
		Roles:       claims.Roles,
		Permissions: claims.Permissions,
		rolesSet:    toSet(claims.Roles),
		permsSet:    toSet(claims.Permissions),
	}
	return p, nil
}

func toSet(items []string) map[string]struct{} {
	m := make(map[string]struct{}, len(items))
	for _, it := range items {
		m[it] = struct{}{}
	}
	return m
}

// --- context plumbing --------------------------------------------------------

type ctxKey struct{}

// ContextWithPrincipal stores the principal on the context.
func ContextWithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// PrincipalFromContext returns the principal and whether one was present.
func PrincipalFromContext(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(*Principal)
	return p, ok
}
