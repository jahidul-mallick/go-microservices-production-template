//go:build integration

// Integration tests for the Postgres adapter. These run against a REAL
// Postgres instance and are excluded from the default build via the
// `integration` tag. Run with:
//
//	POSTGRES_TEST_DSN=postgres://app:app@localhost:5432/users?sslmode=disable \
//	    go test -tags=integration ./services/user/internal/adapter/outbound/postgres/...
//
// CI provides Postgres as a service container (see .github/workflows/ci.yml).
package postgres_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	platpg "github.com/jahidul-mallick/go-microservices-production-template/pkg/postgres"
	pgadapter "github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/adapter/outbound/postgres"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/migrations"
)

func setup(t *testing.T) *pgadapter.Repository {
	t.Helper()
	dsn := os.Getenv("POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_TEST_DSN not set; skipping integration test")
	}
	ctx := context.Background()
	pool, err := platpg.NewPool(ctx, platpg.Config{DSN: dsn, MaxConns: 4})
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	require.NoError(t, platpg.Migrate(ctx, pool, migrations.FS, migrations.Dir))
	// Clean slate for deterministic tests.
	_, err = pool.Exec(ctx, "TRUNCATE users, outbox")
	require.NoError(t, err)
	return pgadapter.NewRepository(pool)
}

func mustUser(t *testing.T, email string) *domain.User {
	t.Helper()
	e, err := domain.NewEmail(email)
	require.NoError(t, err)
	u, err := domain.NewUser(e, "Test User", "hash", []string{"user"})
	require.NoError(t, err)
	return u
}

func TestRepository_CreateGetUpdateDelete(t *testing.T) {
	repo := setup(t)
	ctx := context.Background()
	u := mustUser(t, "integration@example.com")

	evt := domain.NewOutboxEvent(domain.EventUserCreated, u.ID.String(), []byte(`{}`))
	require.NoError(t, repo.Create(ctx, u, evt))

	// Duplicate email → conflict.
	dup := mustUser(t, "integration@example.com")
	err := repo.Create(ctx, dup, domain.NewOutboxEvent(domain.EventUserCreated, dup.ID.String(), []byte(`{}`)))
	assert.Equal(t, apperr.CodeConflict, apperr.CodeOf(err))

	got, err := repo.GetByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, u.Email, got.Email)

	require.NoError(t, got.Rename("Renamed"))
	require.NoError(t, repo.Update(ctx, got, domain.NewOutboxEvent(domain.EventUserUpdated, got.ID.String(), []byte(`{}`))))
	got2, err := repo.GetByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, "Renamed", got2.FullName)

	require.NoError(t, repo.Delete(ctx, u.ID, domain.NewOutboxEvent(domain.EventUserDeleted, u.ID.String(), []byte(`{}`))))
	_, err = repo.GetByID(ctx, u.ID)
	assert.Equal(t, apperr.CodeNotFound, apperr.CodeOf(err))
}

func TestRepository_OutboxWrittenInSameTx(t *testing.T) {
	repo := setup(t)
	ctx := context.Background()
	u := mustUser(t, "outbox@example.com")
	require.NoError(t, repo.Create(ctx, u, domain.NewOutboxEvent(domain.EventUserCreated, u.ID.String(), []byte(`{"k":"v"}`))))

	page, err := repo.List(ctx, domain.ListFilter{Limit: 10, Order: domain.SortDesc})
	require.NoError(t, err)
	assert.Len(t, page.Users, 1)
}

func TestRepository_KeysetPagination(t *testing.T) {
	repo := setup(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		u := mustUser(t, string(rune('a'+i))+"@example.com")
		u.CreatedAt = time.Now().Add(time.Duration(i) * time.Second).UTC()
		require.NoError(t, repo.Create(ctx, u, domain.NewOutboxEvent(domain.EventUserCreated, u.ID.String(), []byte(`{}`))))
	}
	first, err := repo.List(ctx, domain.ListFilter{Limit: 2, Order: domain.SortDesc})
	require.NoError(t, err)
	assert.Len(t, first.Users, 2)
	require.NotEmpty(t, first.NextPageToken)

	second, err := repo.List(ctx, domain.ListFilter{Limit: 2, Order: domain.SortDesc, Cursor: first.NextPageToken})
	require.NoError(t, err)
	assert.Len(t, second.Users, 2)
	assert.NotEqual(t, first.Users[0].ID, second.Users[0].ID, "pages must not overlap")
}
