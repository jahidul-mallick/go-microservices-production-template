// Package http is the inbound REST adapter. It translates HTTP requests into
// application commands and domain results into JSON/Problem responses. It holds
// NO business logic — only mapping and protocol concerns.
package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/httpx"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/app"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"
)

// Handler holds the dependencies for the REST endpoints.
type Handler struct {
	svc *app.Service
}

// NewHandler constructs the REST handler.
func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

// --- DTOs --------------------------------------------------------------------

type createUserRequest struct {
	Email    string   `json:"email"`
	FullName string   `json:"full_name"`
	Password string   `json:"password"`
	Roles    []string `json:"roles,omitempty"`
}

type updateUserRequest struct {
	Email    *string  `json:"email,omitempty"`
	FullName *string  `json:"full_name,omitempty"`
	Status   *string  `json:"status,omitempty"`
	Roles    []string `json:"roles,omitempty"`
}

type userResponse struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	FullName  string    `json:"full_name"`
	Status    string    `json:"status"`
	Roles     []string  `json:"roles"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type listUsersResponse struct {
	Users         []userResponse `json:"users"`
	NextPageToken string         `json:"next_page_token,omitempty"`
}

func toUserResponse(u *domain.User) userResponse {
	return userResponse{
		ID:        u.ID.String(),
		Email:     u.Email.String(),
		FullName:  u.FullName,
		Status:    string(u.Status),
		Roles:     u.Roles,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}

// --- Handlers ----------------------------------------------------------------

// Create handles POST /users.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	user, err := h.svc.Create(r.Context(), app.CreateCommand{
		Email:    req.Email,
		FullName: req.FullName,
		Password: req.Password,
		Roles:    req.Roles,
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/users/"+user.ID.String())
	httpx.JSON(w, http.StatusCreated, toUserResponse(user))
}

// Get handles GET /users/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	user, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toUserResponse(user))
}

// Update handles PATCH /users/{id}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	var req updateUserRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.Error(w, r, err)
		return
	}
	user, err := h.svc.Update(r.Context(), app.UpdateCommand{
		ID:       id,
		Email:    req.Email,
		FullName: req.FullName,
		Status:   req.Status,
		Roles:    req.Roles,
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toUserResponse(user))
}

// Delete handles DELETE /users/{id}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// List handles GET /users.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 0
	if v := q.Get("page_size"); v != "" {
		limit, _ = strconv.Atoi(v)
	}
	order := domain.SortDesc
	if q.Get("order") == "asc" {
		order = domain.SortAsc
	}
	page, err := h.svc.List(r.Context(), domain.ListFilter{
		Query:  q.Get("q"),
		Order:  order,
		Limit:  limit,
		Cursor: q.Get("page_token"),
	})
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	resp := listUsersResponse{
		Users:         make([]userResponse, 0, len(page.Users)),
		NextPageToken: page.NextPageToken,
	}
	for _, u := range page.Users {
		resp.Users = append(resp.Users, toUserResponse(u))
	}
	httpx.JSON(w, http.StatusOK, resp)
}

func parseID(r *http.Request) (uuid.UUID, error) {
	raw := chi.URLParam(r, "id")
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, apperr.Invalid("invalid user id")
	}
	return id, nil
}
