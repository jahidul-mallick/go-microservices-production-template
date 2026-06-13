package app_test

import (
	"context"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/app"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"
)

// --- in-memory fakes (test doubles for the driven ports) --------------------

type fakeRepo struct {
	mu     sync.Mutex
	byID   map[uuid.UUID]*domain.User
	emails map[string]uuid.UUID
	events []domain.OutboxEvent
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{byID: map[uuid.UUID]*domain.User{}, emails: map[string]uuid.UUID{}}
}

func (f *fakeRepo) Create(_ context.Context, u *domain.User, evt domain.OutboxEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.emails[u.Email.String()]; ok {
		return apperr.Conflict("email exists")
	}
	cp := *u
	f.byID[u.ID] = &cp
	f.emails[u.Email.String()] = u.ID
	f.events = append(f.events, evt)
	return nil
}

func (f *fakeRepo) Update(_ context.Context, u *domain.User, evt domain.OutboxEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.byID[u.ID]; !ok {
		return apperr.NotFound("not found")
	}
	if owner, ok := f.emails[u.Email.String()]; ok && owner != u.ID {
		return apperr.Conflict("email exists")
	}
	cp := *u
	f.byID[u.ID] = &cp
	f.emails[u.Email.String()] = u.ID
	f.events = append(f.events, evt)
	return nil
}

func (f *fakeRepo) Delete(_ context.Context, id uuid.UUID, evt domain.OutboxEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.byID[id]
	if !ok {
		return apperr.NotFound("not found")
	}
	delete(f.emails, u.Email.String())
	delete(f.byID, id)
	f.events = append(f.events, evt)
	return nil
}

func (f *fakeRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.byID[id]
	if !ok {
		return nil, apperr.NotFound("not found")
	}
	cp := *u
	return &cp, nil
}

func (f *fakeRepo) GetByEmail(_ context.Context, email domain.Email) (*domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.emails[email.String()]
	if !ok {
		return nil, apperr.NotFound("not found")
	}
	cp := *f.byID[id]
	return &cp, nil
}

func (f *fakeRepo) List(_ context.Context, fil domain.ListFilter) (domain.Page, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var users []*domain.User
	for _, u := range f.byID {
		if fil.Query == "" || strings.Contains(u.Email.String(), fil.Query) {
			cp := *u
			users = append(users, &cp)
		}
	}
	sort.Slice(users, func(i, j int) bool { return users[i].CreatedAt.After(users[j].CreatedAt) })
	if len(users) > fil.Limit {
		users = users[:fil.Limit]
	}
	return domain.Page{Users: users}, nil
}

type fakeCache struct {
	mu sync.Mutex
	m  map[uuid.UUID]*domain.User
}

func newFakeCache() *fakeCache { return &fakeCache{m: map[uuid.UUID]*domain.User{}} }

func (c *fakeCache) GetUser(_ context.Context, id uuid.UUID) (*domain.User, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	u, ok := c.m[id]
	if !ok {
		return nil, apperr.NotFound("miss")
	}
	cp := *u
	return &cp, nil
}

func (c *fakeCache) SetUser(_ context.Context, u *domain.User) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := *u
	c.m[u.ID] = &cp
	return nil
}

func (c *fakeCache) DeleteUser(_ context.Context, id uuid.UUID) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, id)
	return nil
}

type fakeHasher struct{}

func (fakeHasher) Hash(p string) (string, error) { return "hashed:" + p, nil }
func (fakeHasher) Verify(hash, p string) error {
	if hash != "hashed:"+p {
		return apperr.Unauthorized("bad creds")
	}
	return nil
}

func newService() (*app.Service, *fakeRepo, *fakeCache) {
	repo, cache := newFakeRepo(), newFakeCache()
	return app.NewService(repo, cache, fakeHasher{}), repo, cache
}

// --- tests -------------------------------------------------------------------

func TestCreate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		cmd     app.CreateCommand
		wantErr apperr.Code
	}{
		{
			name: "valid",
			cmd:  app.CreateCommand{Email: "Alice@Example.com", FullName: "Alice", Password: "supersecret"},
		},
		{
			name:    "invalid email",
			cmd:     app.CreateCommand{Email: "not-an-email", FullName: "x", Password: "supersecret"},
			wantErr: apperr.CodeInvalid,
		},
		{
			name:    "short password",
			cmd:     app.CreateCommand{Email: "b@example.com", FullName: "Bob", Password: "short"},
			wantErr: apperr.CodeInvalid,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, repo, _ := newService()
			u, err := svc.Create(context.Background(), tc.cmd)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Equal(t, tc.wantErr, apperr.CodeOf(err))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, domain.StatusActive, u.Status)
			assert.Equal(t, "alice@example.com", u.Email.String(), "email should be normalised")
			assert.Equal(t, []string{"user"}, u.Roles, "default role applied")
			assert.NotEqual(t, "supersecret", u.PasswordHash, "password must be hashed")
			assert.Len(t, repo.events, 1, "a UserCreated outbox event is staged")
			assert.Equal(t, domain.EventUserCreated, repo.events[0].Type)
		})
	}
}

func TestCreate_DuplicateEmailConflict(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService()
	cmd := app.CreateCommand{Email: "dup@example.com", FullName: "Dup", Password: "supersecret"}
	_, err := svc.Create(context.Background(), cmd)
	require.NoError(t, err)
	_, err = svc.Create(context.Background(), cmd)
	require.Error(t, err)
	assert.Equal(t, apperr.CodeConflict, apperr.CodeOf(err))
}

func TestGet_CacheAside(t *testing.T) {
	t.Parallel()
	svc, repo, cache := newService()
	created, err := svc.Create(context.Background(), app.CreateCommand{
		Email: "c@example.com", FullName: "Cara", Password: "supersecret",
	})
	require.NoError(t, err)

	// Wipe the cache; first Get repopulates from repo.
	require.NoError(t, cache.DeleteUser(context.Background(), created.ID))
	got, err := svc.Get(context.Background(), created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, got.ID)

	// Now delete from repo but leave the (now-warm) cache: a hit returns it.
	require.NoError(t, repo.Delete(context.Background(), created.ID, domain.OutboxEvent{}))
	got2, err := svc.Get(context.Background(), created.ID)
	require.NoError(t, err, "should be served from cache")
	assert.Equal(t, created.ID, got2.ID)
}

func TestUpdate_PartialAndNotFound(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService()
	created, err := svc.Create(context.Background(), app.CreateCommand{
		Email: "d@example.com", FullName: "Dan", Password: "supersecret",
	})
	require.NoError(t, err)

	newName := "Daniel"
	suspended := string(domain.StatusSuspended)
	updated, err := svc.Update(context.Background(), app.UpdateCommand{
		ID: created.ID, FullName: &newName, Status: &suspended,
	})
	require.NoError(t, err)
	assert.Equal(t, "Daniel", updated.FullName)
	assert.Equal(t, domain.StatusSuspended, updated.Status)
	assert.Equal(t, created.Email, updated.Email, "unspecified fields unchanged")

	_, err = svc.Update(context.Background(), app.UpdateCommand{ID: uuid.New(), FullName: &newName})
	assert.Equal(t, apperr.CodeNotFound, apperr.CodeOf(err))
}

func TestDelete(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService()
	created, err := svc.Create(context.Background(), app.CreateCommand{
		Email: "e@example.com", FullName: "Eve", Password: "supersecret",
	})
	require.NoError(t, err)
	require.NoError(t, svc.Delete(context.Background(), created.ID))

	_, err = svc.Get(context.Background(), created.ID)
	assert.Equal(t, apperr.CodeNotFound, apperr.CodeOf(err))

	err = svc.Delete(context.Background(), created.ID)
	assert.Equal(t, apperr.CodeNotFound, apperr.CodeOf(err))
}
