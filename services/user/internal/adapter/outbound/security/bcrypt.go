// Package security provides the password-hashing adapter (a driven adapter
// implementing domain.PasswordHasher). bcrypt is used for its adaptive cost;
// argon2id is a drop-in alternative behind the same port.
package security

import (
	"golang.org/x/crypto/bcrypt"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"
)

// BcryptHasher implements domain.PasswordHasher using bcrypt.
type BcryptHasher struct {
	cost int
}

// NewBcryptHasher returns a hasher with the given cost (10–14 typical; higher =
// slower = more brute-force resistant). Defaults to bcrypt.DefaultCost.
func NewBcryptHasher(cost int) *BcryptHasher {
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		cost = bcrypt.DefaultCost
	}
	return &BcryptHasher{cost: cost}
}

// Hash returns the bcrypt hash of the plaintext password.
func (h *BcryptHasher) Hash(plaintext string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plaintext), h.cost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Verify reports whether plaintext matches the stored hash.
func (h *BcryptHasher) Verify(hash, plaintext string) error {
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(plaintext)); err != nil {
		return apperr.Wrap(err, apperr.CodeUnauthorized, "invalid credentials")
	}
	return nil
}

var _ domain.PasswordHasher = (*BcryptHasher)(nil)
