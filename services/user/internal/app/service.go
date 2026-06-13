// Package app holds the application layer: use cases that orchestrate the
// domain and the driven ports. It contains no transport or storage details —
// only business workflow. This is where transactions, caching policy and event
// emission are coordinated.
package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/log"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"
)

var tracer = otel.Tracer("user-service/app")

// Service implements the user use cases. It depends only on domain ports.
type Service struct {
	repo   domain.Repository
	cache  domain.Cache
	hasher domain.PasswordHasher
}

// NewService wires the use-case layer.
func NewService(repo domain.Repository, cache domain.Cache, hasher domain.PasswordHasher) *Service {
	return &Service{repo: repo, cache: cache, hasher: hasher}
}

// --- Commands / queries ------------------------------------------------------

// CreateCommand is the input to Create.
type CreateCommand struct {
	Email    string
	FullName string
	Password string
	Roles    []string
}

// UpdateCommand carries a partial update; nil pointers mean "leave unchanged".
type UpdateCommand struct {
	ID       uuid.UUID
	Email    *string
	FullName *string
	Status   *string
	Roles    []string
}

const (
	minPasswordLen = 8
	maxPasswordLen = 128
	defaultLimit   = 20
	maxLimit       = 100
)

// Create validates input, hashes the password, persists the user and stages a
// UserCreated event atomically (transactional outbox), then warms the cache.
func (s *Service) Create(ctx context.Context, cmd CreateCommand) (*domain.User, error) {
	ctx, span := tracer.Start(ctx, "UserService.Create")
	defer span.End()

	email, err := domain.NewEmail(cmd.Email)
	if err != nil {
		return nil, err
	}
	if err := validatePassword(cmd.Password); err != nil {
		return nil, err
	}
	hash, err := s.hasher.Hash(cmd.Password)
	if err != nil {
		return nil, apperr.Wrap(err, apperr.CodeInternal, "failed to hash password")
	}

	user, err := domain.NewUser(email, cmd.FullName, hash, cmd.Roles)
	if err != nil {
		return nil, err
	}
	span.SetAttributes(attribute.String("user.id", user.ID.String()))

	evt := domain.NewOutboxEvent(domain.EventUserCreated, user.ID.String(), eventPayload(user))
	if err := s.repo.Create(ctx, user, evt); err != nil {
		return nil, err // repo maps unique-violation → CodeConflict
	}

	s.warmCache(ctx, user)
	log.FromContext(ctx).Info("user created", "user_id", user.ID)
	return user, nil
}

// Get returns a user by ID using a read-through (cache-aside) strategy.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	ctx, span := tracer.Start(ctx, "UserService.Get",
		trace.WithAttributes(attribute.String("user.id", id.String())))
	defer span.End()

	if u, err := s.cache.GetUser(ctx, id); err == nil {
		span.SetAttributes(attribute.Bool("cache.hit", true))
		return u, nil
	} else if apperr.CodeOf(err) != apperr.CodeNotFound {
		// Cache backend error: log and fall through to the source of truth.
		log.FromContext(ctx).Warn("cache get failed; falling back to db", "error", err)
	}
	span.SetAttributes(attribute.Bool("cache.hit", false))

	u, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	s.warmCache(ctx, u)
	return u, nil
}

// Update applies a partial update, re-validating any changed fields, stages a
// UserUpdated event, and invalidates the cache.
func (s *Service) Update(ctx context.Context, cmd UpdateCommand) (*domain.User, error) {
	ctx, span := tracer.Start(ctx, "UserService.Update",
		trace.WithAttributes(attribute.String("user.id", cmd.ID.String())))
	defer span.End()

	user, err := s.repo.GetByID(ctx, cmd.ID)
	if err != nil {
		return nil, err
	}

	if cmd.Email != nil {
		email, err := domain.NewEmail(*cmd.Email)
		if err != nil {
			return nil, err
		}
		user.ChangeEmail(email)
	}
	if cmd.FullName != nil {
		if err := user.Rename(*cmd.FullName); err != nil {
			return nil, err
		}
	}
	if cmd.Status != nil {
		if err := user.SetStatus(domain.Status(*cmd.Status)); err != nil {
			return nil, err
		}
	}
	if len(cmd.Roles) > 0 {
		if err := user.SetRoles(cmd.Roles); err != nil {
			return nil, err
		}
	}

	evt := domain.NewOutboxEvent(domain.EventUserUpdated, user.ID.String(), eventPayload(user))
	if err := s.repo.Update(ctx, user, evt); err != nil {
		return nil, err
	}
	s.invalidate(ctx, user.ID)
	log.FromContext(ctx).Info("user updated", "user_id", user.ID)
	return user, nil
}

// Delete removes a user and stages a UserDeleted event atomically.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "UserService.Delete",
		trace.WithAttributes(attribute.String("user.id", id.String())))
	defer span.End()

	payload, _ := json.Marshal(map[string]any{"id": id.String(), "deleted_at": time.Now().UTC()})
	evt := domain.NewOutboxEvent(domain.EventUserDeleted, id.String(), payload)
	if err := s.repo.Delete(ctx, id, evt); err != nil {
		return err
	}
	s.invalidate(ctx, id)
	log.FromContext(ctx).Info("user deleted", "user_id", id)
	return nil
}

// List returns a keyset-paginated page of users.
func (s *Service) List(ctx context.Context, f domain.ListFilter) (domain.Page, error) {
	ctx, span := tracer.Start(ctx, "UserService.List")
	defer span.End()

	if f.Limit <= 0 {
		f.Limit = defaultLimit
	}
	if f.Limit > maxLimit {
		f.Limit = maxLimit
	}
	if f.Order != domain.SortAsc && f.Order != domain.SortDesc {
		f.Order = domain.SortDesc
	}
	return s.repo.List(ctx, f)
}

// --- helpers -----------------------------------------------------------------

func (s *Service) warmCache(ctx context.Context, u *domain.User) {
	if err := s.cache.SetUser(ctx, u); err != nil {
		log.FromContext(ctx).Warn("cache set failed", "user_id", u.ID, "error", err)
	}
}

func (s *Service) invalidate(ctx context.Context, id uuid.UUID) {
	if err := s.cache.DeleteUser(ctx, id); err != nil {
		log.FromContext(ctx).Warn("cache invalidate failed", "user_id", id, "error", err)
	}
}

func validatePassword(p string) error {
	if l := len(p); l < minPasswordLen || l > maxPasswordLen {
		return apperr.Invalid("password must be between 8 and 128 characters")
	}
	return nil
}

// eventPayload is the JSON body published for a user state change. It is a
// deliberately minimal, PII-aware projection (no password hash).
func eventPayload(u *domain.User) []byte {
	b, _ := json.Marshal(struct {
		ID        string    `json:"id"`
		Email     string    `json:"email"`
		FullName  string    `json:"full_name"`
		Status    string    `json:"status"`
		Roles     []string  `json:"roles"`
		UpdatedAt time.Time `json:"updated_at"`
	}{
		ID:        u.ID.String(),
		Email:     u.Email.String(),
		FullName:  u.FullName,
		Status:    string(u.Status),
		Roles:     u.Roles,
		UpdatedAt: u.UpdatedAt,
	})
	return b
}
