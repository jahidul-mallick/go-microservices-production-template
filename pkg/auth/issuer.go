package auth

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// IssuerConfig configures token minting (used in dev/tests; in production an
// external IdP issues tokens and services only ever verify).
type IssuerConfig struct {
	SigningKey string
	Issuer     string
	Audience   string
	TTL        time.Duration
}

// Issuer mints HS256 tokens. This exists so the template is runnable end-to-end
// without standing up an external IdP; do not ship it as a real auth server.
type Issuer struct{ cfg IssuerConfig }

// NewIssuer constructs an Issuer.
func NewIssuer(cfg IssuerConfig) *Issuer { return &Issuer{cfg: cfg} }

// Mint creates a signed token for the given subject, roles and permissions.
func (i *Issuer) Mint(subject, email string, roles, perms []string) (string, error) {
	now := time.Now()
	ttl := i.cfg.TTL
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject,
			Issuer:    i.cfg.Issuer,
			Audience:  jwt.ClaimStrings{i.cfg.Audience},
			ID:        uuid.NewString(),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		Roles:       roles,
		Permissions: perms,
		Email:       email,
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString([]byte(i.cfg.SigningKey))
}
