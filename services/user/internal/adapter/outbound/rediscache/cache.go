// Package rediscache is the caching adapter (implements domain.Cache) using a
// cache-aside strategy with a bounded TTL. The cached projection deliberately
// OMITS the password hash: a cache compromise must never leak credential
// material, and read paths never need it.
package rediscache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"
)

// Cache implements domain.Cache against Redis.
type Cache struct {
	client *redis.Client
	ttl    time.Duration
	prefix string
}

// NewCache constructs the Redis cache adapter.
func NewCache(client *redis.Client, ttl time.Duration) *Cache {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &Cache{client: client, ttl: ttl, prefix: "user:"}
}

var _ domain.Cache = (*Cache)(nil)

// userDTO is the cached projection (no password hash, no internal-only fields).
type userDTO struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	FullName  string    `json:"full_name"`
	Status    string    `json:"status"`
	Roles     []string  `json:"roles"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (c *Cache) key(id uuid.UUID) string { return c.prefix + id.String() }

// GetUser returns the cached user, or apperr.CodeNotFound on a miss so the
// application layer transparently falls through to the repository.
func (c *Cache) GetUser(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	raw, err := c.client.Get(ctx, c.key(id)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, apperr.NotFound("cache miss")
		}
		return nil, fmt.Errorf("redis get: %w", err)
	}
	var dto userDTO
	if err := json.Unmarshal(raw, &dto); err != nil {
		return nil, fmt.Errorf("unmarshal cached user: %w", err)
	}
	return &domain.User{
		ID:        dto.ID,
		Email:     domain.Email(dto.Email),
		FullName:  dto.FullName,
		Status:    domain.Status(dto.Status),
		Roles:     dto.Roles,
		CreatedAt: dto.CreatedAt,
		UpdatedAt: dto.UpdatedAt,
	}, nil
}

// SetUser caches the user projection with the configured TTL.
func (c *Cache) SetUser(ctx context.Context, u *domain.User) error {
	dto := userDTO{
		ID:        u.ID,
		Email:     u.Email.String(),
		FullName:  u.FullName,
		Status:    string(u.Status),
		Roles:     u.Roles,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
	b, err := json.Marshal(dto)
	if err != nil {
		return fmt.Errorf("marshal user: %w", err)
	}
	return c.client.Set(ctx, c.key(u.ID), b, c.ttl).Err()
}

// DeleteUser evicts the user from the cache (write-through invalidation).
func (c *Cache) DeleteUser(ctx context.Context, id uuid.UUID) error {
	return c.client.Del(ctx, c.key(id)).Err()
}
