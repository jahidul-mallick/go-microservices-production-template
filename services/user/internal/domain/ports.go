package domain

import (
	"context"

	"github.com/google/uuid"
)

// SortOrder for list queries.
type SortOrder string

// Sort orders for list queries.
const (
	SortAsc  SortOrder = "asc"
	SortDesc SortOrder = "desc"
)

// ListFilter parameterises a keyset-paginated list query.
type ListFilter struct {
	Query  string    // case-insensitive substring on email/full_name
	Order  SortOrder // by created_at
	Limit  int       // page size (server-clamped)
	Cursor string    // opaque keyset cursor from the previous page
}

// Page is a slice of users plus the cursor for the next page.
type Page struct {
	Users         []*User
	NextPageToken string
}

// --- Driven ports (the hexagon's outbound dependencies) ---------------------
// The application layer depends on these interfaces; infrastructure adapters
// implement them. This is dependency inversion in action.

// Repository persists Users and, atomically, their domain events (outbox).
// The event argument is written in the SAME transaction as the state change.
type Repository interface {
	Create(ctx context.Context, u *User, evt OutboxEvent) error
	Update(ctx context.Context, u *User, evt OutboxEvent) error
	Delete(ctx context.Context, id uuid.UUID, evt OutboxEvent) error
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetByEmail(ctx context.Context, email Email) (*User, error)
	List(ctx context.Context, f ListFilter) (Page, error)
}

// Cache is a best-effort read-through cache for single-user reads (cache-aside).
// Misses MUST be reported as apperr.CodeNotFound so callers fall through to the
// repository; cache errors should be logged and treated as a miss, never fatal.
type Cache interface {
	GetUser(ctx context.Context, id uuid.UUID) (*User, error)
	SetUser(ctx context.Context, u *User) error
	DeleteUser(ctx context.Context, id uuid.UUID) error
}

// PasswordHasher abstracts the password hashing algorithm so the domain/app
// never depend on a concrete library (bcrypt/argon2id are swappable).
type PasswordHasher interface {
	Hash(plaintext string) (string, error)
	Verify(hash, plaintext string) error
}

// EventPublisher publishes a staged outbox event to the message broker. Used by
// the outbox relay, not by the use cases (which only stage events).
type EventPublisher interface {
	Publish(ctx context.Context, evt OutboxEvent) error
}
