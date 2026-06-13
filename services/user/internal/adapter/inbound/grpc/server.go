// Package grpc is the inbound gRPC adapter. It implements the generated
// userv1.UserServiceServer by translating protobuf messages to/from application
// commands and domain objects. Like the HTTP adapter, it contains only mapping.
package grpc

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/jahidul-mallick/go-microservices-production-template/api/gen/go/platform/common/v1"
	userv1 "github.com/jahidul-mallick/go-microservices-production-template/api/gen/go/platform/user/v1"
	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/app"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"

	"github.com/google/uuid"
)

// Server adapts app.Service to the gRPC contract.
type Server struct {
	userv1.UnimplementedUserServiceServer
	svc *app.Service
}

// NewServer constructs the gRPC adapter.
func NewServer(svc *app.Service) *Server { return &Server{svc: svc} }

// CreateUser implements userv1.UserServiceServer.
func (s *Server) CreateUser(ctx context.Context, req *userv1.CreateUserRequest) (*userv1.CreateUserResponse, error) {
	user, err := s.svc.Create(ctx, app.CreateCommand{
		Email:    req.GetEmail(),
		FullName: req.GetFullName(),
		Password: req.GetPassword(),
		Roles:    req.GetRoles(),
	})
	if err != nil {
		return nil, err // interceptor maps to the right gRPC status
	}
	return &userv1.CreateUserResponse{User: toProto(user)}, nil
}

// GetUser implements userv1.UserServiceServer.
func (s *Server) GetUser(ctx context.Context, req *userv1.GetUserRequest) (*userv1.GetUserResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, apperr.Invalid("invalid user id")
	}
	user, err := s.svc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return &userv1.GetUserResponse{User: toProto(user)}, nil
}

// UpdateUser implements userv1.UserServiceServer (partial update via FieldMask).
func (s *Server) UpdateUser(ctx context.Context, req *userv1.UpdateUserRequest) (*userv1.UpdateUserResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, apperr.Invalid("invalid user id")
	}
	cmd := app.UpdateCommand{ID: id}
	src := req.GetUser()

	paths := req.GetUpdateMask().GetPaths()
	apply := func(field string) bool {
		if len(paths) == 0 {
			return src != nil // no mask ⇒ update whatever was provided
		}
		for _, p := range paths {
			if p == field {
				return true
			}
		}
		return false
	}

	if src != nil {
		if apply("email") {
			v := src.GetEmail()
			cmd.Email = &v
		}
		if apply("full_name") {
			v := src.GetFullName()
			cmd.FullName = &v
		}
		if apply("status") {
			v := fromProtoStatus(src.GetStatus())
			cmd.Status = &v
		}
		if apply("roles") {
			cmd.Roles = src.GetRoles()
		}
	}

	user, err := s.svc.Update(ctx, cmd)
	if err != nil {
		return nil, err
	}
	return &userv1.UpdateUserResponse{User: toProto(user)}, nil
}

// DeleteUser implements userv1.UserServiceServer.
func (s *Server) DeleteUser(ctx context.Context, req *userv1.DeleteUserRequest) (*userv1.DeleteUserResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, apperr.Invalid("invalid user id")
	}
	if err := s.svc.Delete(ctx, id); err != nil {
		return nil, err
	}
	return &userv1.DeleteUserResponse{}, nil
}

// ListUsers implements userv1.UserServiceServer.
func (s *Server) ListUsers(ctx context.Context, req *userv1.ListUsersRequest) (*userv1.ListUsersResponse, error) {
	order := domain.SortDesc
	if req.GetOrder() == 1 { // SORT_ORDER_ASC
		order = domain.SortAsc
	}
	page, err := s.svc.List(ctx, domain.ListFilter{
		Query:  req.GetQuery(),
		Order:  order,
		Limit:  int(req.GetPage().GetPageSize()),
		Cursor: req.GetPage().GetPageToken(),
	})
	if err != nil {
		return nil, err
	}
	resp := &userv1.ListUsersResponse{
		Users: make([]*userv1.User, 0, len(page.Users)),
		Page:  &commonv1.PageResponse{NextPageToken: page.NextPageToken},
	}
	for _, u := range page.Users {
		resp.Users = append(resp.Users, toProto(u))
	}
	return resp, nil
}

func toProto(u *domain.User) *userv1.User {
	return &userv1.User{
		Id:        u.ID.String(),
		Email:     u.Email.String(),
		FullName:  u.FullName,
		Status:    toProtoStatus(u.Status),
		Roles:     u.Roles,
		CreatedAt: timestamppb.New(u.CreatedAt),
		UpdatedAt: timestamppb.New(u.UpdatedAt),
	}
}

func toProtoStatus(s domain.Status) userv1.UserStatus {
	switch s {
	case domain.StatusActive:
		return userv1.UserStatus_USER_STATUS_ACTIVE
	case domain.StatusSuspended:
		return userv1.UserStatus_USER_STATUS_SUSPENDED
	case domain.StatusDeactivated:
		return userv1.UserStatus_USER_STATUS_DEACTIVATED
	default:
		return userv1.UserStatus_USER_STATUS_UNSPECIFIED
	}
}

func fromProtoStatus(s userv1.UserStatus) string {
	switch s {
	case userv1.UserStatus_USER_STATUS_ACTIVE:
		return string(domain.StatusActive)
	case userv1.UserStatus_USER_STATUS_SUSPENDED:
		return string(domain.StatusSuspended)
	case userv1.UserStatus_USER_STATUS_DEACTIVATED:
		return string(domain.StatusDeactivated)
	default:
		return ""
	}
}
