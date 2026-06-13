package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	"github.com/jahidul-mallick/go-microservices-production-template/services/user/internal/domain"
)

func TestNewEmail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"normalises case and trims", "  Alice@Example.COM ", "alice@example.com", false},
		{"empty", "", "", true},
		{"missing @", "alice.example.com", "", true},
		{"valid", "bob@example.io", "bob@example.io", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.NewEmail(tc.in)
			if tc.wantErr {
				require.Error(t, err)
				assert.Equal(t, apperr.CodeInvalid, apperr.CodeOf(err))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got.String())
		})
	}
}

func TestNewUser_Invariants(t *testing.T) {
	t.Parallel()
	email, _ := domain.NewEmail("u@example.com")

	t.Run("defaults", func(t *testing.T) {
		t.Parallel()
		u, err := domain.NewUser(email, "User", "hash", nil)
		require.NoError(t, err)
		assert.Equal(t, domain.StatusActive, u.Status)
		assert.Equal(t, []string{"user"}, u.Roles)
		assert.NotEqual(t, u.ID.String(), "00000000-0000-0000-0000-000000000000")
		assert.False(t, u.CreatedAt.IsZero())
	})

	t.Run("empty name rejected", func(t *testing.T) {
		t.Parallel()
		_, err := domain.NewUser(email, "   ", "hash", nil)
		require.Error(t, err)
		assert.Equal(t, apperr.CodeInvalid, apperr.CodeOf(err))
	})

	t.Run("missing password hash rejected", func(t *testing.T) {
		t.Parallel()
		_, err := domain.NewUser(email, "User", "", nil)
		require.Error(t, err)
		assert.Equal(t, apperr.CodeInvalid, apperr.CodeOf(err))
	})

	t.Run("roles deduplicated", func(t *testing.T) {
		t.Parallel()
		u, err := domain.NewUser(email, "User", "hash", []string{"admin", "admin", "user"})
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"admin", "user"}, u.Roles)
	})
}

func TestUser_StateTransitions(t *testing.T) {
	t.Parallel()
	email, _ := domain.NewEmail("u@example.com")
	u, _ := domain.NewUser(email, "User", "hash", nil)
	before := u.UpdatedAt

	require.NoError(t, u.SetStatus(domain.StatusSuspended))
	assert.Equal(t, domain.StatusSuspended, u.Status)
	assert.True(t, u.UpdatedAt.After(before) || u.UpdatedAt.Equal(before))

	require.Error(t, u.SetStatus("bogus"))
	require.Error(t, u.SetRoles(nil))
	require.NoError(t, u.Rename("New Name"))
	assert.Equal(t, "New Name", u.FullName)
}
