package auth_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/auth"
	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
)

const testKey = "test-signing-key-at-least-32-bytes-long!"

func newPair() (*auth.Issuer, *auth.Verifier) {
	iss := auth.NewIssuer(auth.IssuerConfig{
		SigningKey: testKey, Issuer: "iss", Audience: "aud", TTL: time.Minute,
	})
	ver := auth.NewVerifier(auth.VerifierConfig{
		SigningKey: testKey, Issuer: "iss", Audience: "aud", Leeway: time.Second,
	})
	return iss, ver
}

func TestIssueAndVerifyRoundTrip(t *testing.T) {
	t.Parallel()
	iss, ver := newPair()

	token, err := iss.Mint("user-123", "u@example.com", []string{"admin"}, []string{"users:write"})
	require.NoError(t, err)

	p, err := ver.Parse(token)
	require.NoError(t, err)
	assert.Equal(t, "user-123", p.Subject)
	assert.True(t, p.HasRole("admin"))
	assert.False(t, p.HasRole("nope"))
	assert.True(t, p.HasPermission("users:write"))
	assert.False(t, p.HasPermission("users:read"))
}

func TestVerifyRejectsTamperedToken(t *testing.T) {
	t.Parallel()
	iss, ver := newPair()
	token, err := iss.Mint("u", "u@example.com", nil, nil)
	require.NoError(t, err)

	_, err = ver.Parse(token + "x")
	require.Error(t, err)
	assert.Equal(t, apperr.CodeUnauthorized, apperr.CodeOf(err))
}

func TestVerifyRejectsWrongIssuer(t *testing.T) {
	t.Parallel()
	iss := auth.NewIssuer(auth.IssuerConfig{SigningKey: testKey, Issuer: "evil", Audience: "aud", TTL: time.Minute})
	ver := auth.NewVerifier(auth.VerifierConfig{SigningKey: testKey, Issuer: "iss", Audience: "aud"})
	token, _ := iss.Mint("u", "", nil, nil)

	_, err := ver.Parse(token)
	require.Error(t, err)
	assert.Equal(t, apperr.CodeUnauthorized, apperr.CodeOf(err))
}

func TestVerifyRejectsExpired(t *testing.T) {
	t.Parallel()
	iss := auth.NewIssuer(auth.IssuerConfig{SigningKey: testKey, Issuer: "iss", Audience: "aud", TTL: time.Millisecond})
	// No leeway, so the token is invalid the moment it expires.
	ver := auth.NewVerifier(auth.VerifierConfig{SigningKey: testKey, Issuer: "iss", Audience: "aud"})
	token, _ := iss.Mint("u", "", nil, nil)
	time.Sleep(20 * time.Millisecond)

	_, err := ver.Parse(token)
	require.Error(t, err)
	assert.Equal(t, apperr.CodeUnauthorized, apperr.CodeOf(err))
}
