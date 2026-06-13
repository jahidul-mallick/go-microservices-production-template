package grpc_test

import (
	"context"
	"net"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	userv1 "github.com/jahidul-mallick/go-microservices-production-template/api/gen/go/platform/user/v1"
	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/grpcx"
	grpcadapter "github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/adapter/inbound/grpc"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/app"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"
)

// startServer spins the gRPC adapter on an in-memory bufconn listener and
// returns a connected client. This is a true contract test: requests flow
// through the generated stubs, the interceptor chain, and the real adapter.
func startServer(t *testing.T) userv1.UserServiceClient {
	t.Helper()
	svc := app.NewService(newMemRepo(), newMemCache(), passthroughHasher{})
	srv := grpcx.NewServer()
	userv1.RegisterUserServiceServer(srv, grpcadapter.NewServer(svc))

	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return userv1.NewUserServiceClient(conn)
}

func TestGRPC_CreateThenGet(t *testing.T) {
	t.Parallel()
	client := startServer(t)
	ctx := context.Background()

	created, err := client.CreateUser(ctx, &userv1.CreateUserRequest{
		Email: "grpc@example.com", FullName: "Grpc User", Password: "supersecret", Roles: []string{"user"},
	})
	require.NoError(t, err)
	assert.Equal(t, "grpc@example.com", created.GetUser().GetEmail())
	assert.Equal(t, userv1.UserStatus_USER_STATUS_ACTIVE, created.GetUser().GetStatus())

	got, err := client.GetUser(ctx, &userv1.GetUserRequest{Id: created.GetUser().GetId()})
	require.NoError(t, err)
	assert.Equal(t, created.GetUser().GetId(), got.GetUser().GetId())
}

func TestGRPC_GetNotFoundMapsToCode(t *testing.T) {
	t.Parallel()
	client := startServer(t)
	_, err := client.GetUser(context.Background(), &userv1.GetUserRequest{Id: uuid.NewString()})
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err), "domain NotFound must surface as gRPC NOT_FOUND")
}

func TestGRPC_InvalidIDMapsToInvalidArgument(t *testing.T) {
	t.Parallel()
	client := startServer(t)
	_, err := client.GetUser(context.Background(), &userv1.GetUserRequest{Id: "not-a-uuid"})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

// --- minimal in-memory doubles ----------------------------------------------

type memRepo struct {
	mu   sync.Mutex
	byID map[uuid.UUID]*domain.User
	mail map[string]uuid.UUID
}

func newMemRepo() *memRepo {
	return &memRepo{byID: map[uuid.UUID]*domain.User{}, mail: map[string]uuid.UUID{}}
}

func (m *memRepo) Create(_ context.Context, u *domain.User, _ domain.OutboxEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.mail[u.Email.String()]; ok {
		return apperr.Conflict("exists")
	}
	cp := *u
	m.byID[u.ID] = &cp
	m.mail[u.Email.String()] = u.ID
	return nil
}

func (m *memRepo) Update(_ context.Context, u *domain.User, _ domain.OutboxEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byID[u.ID]; !ok {
		return apperr.NotFound("nf")
	}
	cp := *u
	m.byID[u.ID] = &cp
	return nil
}

func (m *memRepo) Delete(_ context.Context, id uuid.UUID, _ domain.OutboxEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byID[id]; !ok {
		return apperr.NotFound("nf")
	}
	delete(m.byID, id)
	return nil
}

func (m *memRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.byID[id]
	if !ok {
		return nil, apperr.NotFound("nf")
	}
	cp := *u
	return &cp, nil
}

func (m *memRepo) GetByEmail(_ context.Context, _ domain.Email) (*domain.User, error) {
	return nil, apperr.NotFound("nf")
}

func (m *memRepo) List(_ context.Context, _ domain.ListFilter) (domain.Page, error) {
	return domain.Page{}, nil
}

type memCache struct {
	mu sync.Mutex
	m  map[uuid.UUID]*domain.User
}

func newMemCache() *memCache { return &memCache{m: map[uuid.UUID]*domain.User{}} }
func (c *memCache) GetUser(_ context.Context, id uuid.UUID) (*domain.User, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if u, ok := c.m[id]; ok {
		cp := *u
		return &cp, nil
	}
	return nil, apperr.NotFound("miss")
}

func (c *memCache) SetUser(_ context.Context, u *domain.User) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := *u
	c.m[u.ID] = &cp
	return nil
}

func (c *memCache) DeleteUser(_ context.Context, id uuid.UUID) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.m, id)
	return nil
}

type passthroughHasher struct{}

func (passthroughHasher) Hash(p string) (string, error) { return "h:" + p, nil }
func (passthroughHasher) Verify(h, p string) error {
	if h != "h:"+p {
		return apperr.Unauthorized("bad")
	}
	return nil
}
