// Package domain is the heart of the hexagon. It holds the User aggregate, its
// value objects and invariants, the domain events it emits, and the ports
// (interfaces) the application layer depends on. It imports NO infrastructure
// (no SQL, HTTP, gRPC, Kafka) — dependencies point inward. The only shared
// import is pkg/errors, which is itself transport-agnostic.
package domain

import (
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
)

// Status is the account lifecycle state.
type Status string

// Account lifecycle states.
const (
	StatusActive      Status = "active"
	StatusSuspended   Status = "suspended"
	StatusDeactivated Status = "deactivated"
)

// Valid reports whether the status is a recognised value.
func (s Status) Valid() bool {
	switch s {
	case StatusActive, StatusSuspended, StatusDeactivated:
		return true
	default:
		return false
	}
}

// Email is a validated, normalised email value object. Constructing one is the
// only way to obtain a valid Email, so the rest of the domain can trust it.
type Email string

// NewEmail validates and normalises (lower-cases, trims) an email address.
func NewEmail(raw string) (Email, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return "", apperr.Invalid("email is required")
	}
	if len(v) > 254 {
		return "", apperr.Invalid("email exceeds 254 characters")
	}
	if _, err := mail.ParseAddress(v); err != nil {
		return "", apperr.Invalid("email is not a valid address")
	}
	return Email(v), nil
}

func (e Email) String() string { return string(e) }

// User is the aggregate root for the identity domain.
type User struct {
	ID           uuid.UUID
	Email        Email
	FullName     string
	PasswordHash string // bcrypt hash; never the plaintext, never logged
	Status       Status
	Roles        []string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

const (
	minNameLen = 1
	maxNameLen = 256
)

// NewUser creates a valid, active User. passwordHash must already be hashed by
// the application layer (the domain doesn't know about bcrypt). It enforces all
// creation invariants so an invalid User can never exist in memory.
func NewUser(email Email, fullName, passwordHash string, roles []string) (*User, error) {
	name := strings.TrimSpace(fullName)
	if l := len(name); l < minNameLen || l > maxNameLen {
		return nil, apperr.Invalid("full_name must be between 1 and 256 characters")
	}
	if passwordHash == "" {
		return nil, apperr.Invalid("password hash is required")
	}
	if len(roles) == 0 {
		roles = []string{"user"}
	}
	now := time.Now().UTC()
	return &User{
		ID:           uuid.New(),
		Email:        email,
		FullName:     name,
		PasswordHash: passwordHash,
		Status:       StatusActive,
		Roles:        dedupe(roles),
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

// Rename changes the display name, enforcing the length invariant.
func (u *User) Rename(fullName string) error {
	name := strings.TrimSpace(fullName)
	if l := len(name); l < minNameLen || l > maxNameLen {
		return apperr.Invalid("full_name must be between 1 and 256 characters")
	}
	u.FullName = name
	u.touch()
	return nil
}

// ChangeEmail updates the email to a new validated value.
func (u *User) ChangeEmail(email Email) {
	u.Email = email
	u.touch()
}

// SetStatus transitions the account to a new lifecycle state.
func (u *User) SetStatus(s Status) error {
	if !s.Valid() {
		return apperr.Invalid("unknown user status: " + string(s))
	}
	u.Status = s
	u.touch()
	return nil
}

// SetRoles replaces the role set (deduplicated, non-empty).
func (u *User) SetRoles(roles []string) error {
	if len(roles) == 0 {
		return apperr.Invalid("a user must have at least one role")
	}
	u.Roles = dedupe(roles)
	u.touch()
	return nil
}

func (u *User) touch() { u.UpdatedAt = time.Now().UTC() }

func dedupe(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
