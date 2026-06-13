// Package postgres is the storage adapter for the user domain. It implements
// domain.Repository against PostgreSQL using pgx, and crucially writes the
// aggregate change and its outbox event inside a single transaction — the
// transactional outbox pattern that makes "save state + publish event" atomic.
package postgres

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"
)

const uniqueViolation = "23505"

// Repository implements domain.Repository.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository constructs the repository.
func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

var _ domain.Repository = (*Repository)(nil)

// Create inserts the user and its outbox event atomically.
func (r *Repository) Create(ctx context.Context, u *domain.User, evt domain.OutboxEvent) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id, email, full_name, password_hash, status, roles, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			u.ID, u.Email.String(), u.FullName, u.PasswordHash, string(u.Status), u.Roles, u.CreatedAt, u.UpdatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
				return apperr.Conflict("a user with that email already exists")
			}
			return fmt.Errorf("insert user: %w", err)
		}
		return insertOutbox(ctx, tx, evt)
	})
}

// Update persists changes to an existing user plus its outbox event.
func (r *Repository) Update(ctx context.Context, u *domain.User, evt domain.OutboxEvent) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		ct, err := tx.Exec(ctx, `
			UPDATE users
			   SET email=$2, full_name=$3, status=$4, roles=$5, updated_at=$6
			 WHERE id=$1`,
			u.ID, u.Email.String(), u.FullName, string(u.Status), u.Roles, u.UpdatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
				return apperr.Conflict("a user with that email already exists")
			}
			return fmt.Errorf("update user: %w", err)
		}
		if ct.RowsAffected() == 0 {
			return apperr.NotFound("user not found")
		}
		return insertOutbox(ctx, tx, evt)
	})
}

// Delete removes a user and stages its deletion event atomically.
func (r *Repository) Delete(ctx context.Context, id uuid.UUID, evt domain.OutboxEvent) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		ct, err := tx.Exec(ctx, `DELETE FROM users WHERE id=$1`, id)
		if err != nil {
			return fmt.Errorf("delete user: %w", err)
		}
		if ct.RowsAffected() == 0 {
			return apperr.NotFound("user not found")
		}
		return insertOutbox(ctx, tx, evt)
	})
}

// GetByID loads a user by primary key.
func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	row := r.pool.QueryRow(ctx, selectColumns+` WHERE id=$1`, id)
	return scanUser(row)
}

// GetByEmail loads a user by their unique email.
func (r *Repository) GetByEmail(ctx context.Context, email domain.Email) (*domain.User, error) {
	row := r.pool.QueryRow(ctx, selectColumns+` WHERE email=$1`, email.String())
	return scanUser(row)
}

// List returns a keyset-paginated page ordered by (created_at, id).
func (r *Repository) List(ctx context.Context, f domain.ListFilter) (domain.Page, error) {
	var (
		conds []string
		args  []any
	)
	add := func(cond string, vals ...any) {
		conds = append(conds, cond)
		args = append(args, vals...)
	}

	if q := strings.TrimSpace(f.Query); q != "" {
		add(fmt.Sprintf("(email ILIKE $%d OR full_name ILIKE $%d)", len(args)+1, len(args)+1), "%"+q+"%")
	}

	cmp := "<"
	order := "DESC"
	if f.Order == domain.SortAsc {
		cmp, order = ">", "ASC"
	}
	if f.Cursor != "" {
		cur, err := decodeCursor(f.Cursor)
		if err != nil {
			return domain.Page{}, apperr.Invalid("invalid page token")
		}
		add(fmt.Sprintf("(created_at, id) %s ($%d, $%d)", cmp, len(args)+1, len(args)+2), cur.CreatedAt, cur.ID)
	}

	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	// Fetch limit+1 to detect whether another page exists.
	query := fmt.Sprintf("%s%s ORDER BY created_at %s, id %s LIMIT %d",
		selectColumns, where, order, order, f.Limit+1)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return domain.Page{}, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]*domain.User, 0, f.Limit+1)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return domain.Page{}, err
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return domain.Page{}, fmt.Errorf("iterate users: %w", err)
	}

	page := domain.Page{}
	if len(users) > f.Limit {
		last := users[f.Limit-1]
		page.NextPageToken = encodeCursor(cursor{CreatedAt: last.CreatedAt, ID: last.ID})
		users = users[:f.Limit]
	}
	page.Users = users
	return page, nil
}

// --- internals ---------------------------------------------------------------

const selectColumns = `SELECT id, email, full_name, password_hash, status, roles, created_at, updated_at FROM users`

// rowScanner is satisfied by both pgx.Row and pgx.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner) (*domain.User, error) {
	var (
		u     domain.User
		email string
		stat  string
	)
	if err := row.Scan(&u.ID, &email, &u.FullName, &u.PasswordHash, &stat, &u.Roles, &u.CreatedAt, &u.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound("user not found")
		}
		return nil, fmt.Errorf("scan user: %w", err)
	}
	u.Email = domain.Email(email)
	u.Status = domain.Status(stat)
	return &u, nil
}

func insertOutbox(ctx context.Context, tx pgx.Tx, evt domain.OutboxEvent) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO outbox (id, aggregate_type, aggregate_id, event_type, payload, created_at)
		VALUES ($1,$2,$3,$4,$5,$6)`,
		evt.ID, evt.AggregateType, evt.AggregateID, string(evt.Type), evt.Payload, evt.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert outbox: %w", err)
	}
	return nil
}

func (r *Repository) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after a successful commit
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// cursor is the keyset pagination position.
type cursor struct {
	CreatedAt time.Time `json:"c"`
	ID        uuid.UUID `json:"i"`
}

func encodeCursor(c cursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (cursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return cursor{}, err
	}
	var c cursor
	if err := json.Unmarshal(b, &c); err != nil {
		return cursor{}, err
	}
	return c, nil
}
