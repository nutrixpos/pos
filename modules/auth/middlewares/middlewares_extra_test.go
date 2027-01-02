package middlewares

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPasswordHashing(t *testing.T) {
	hash, err := HashPassword("s3cret")
	require.NoError(t, err)
	assert.True(t, CheckPassword("s3cret", hash))
	assert.False(t, CheckPassword("wrong", hash))
}

func TestInternalAuth_AllowAnyOfRoles_Superuser(t *testing.T) {
	auth := NewInternalAuth(testConfig(), NewJWTUtil("test-secret", 24))
	handler := auth.AllowAnyOfRoles(echoClaimsHandler(t), "admin")

	rec := serve(t, handler, "Bearer "+generateTestToken(t, "superuser"))
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = serve(t, handler, "Bearer not-a-token")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestNoAuth_AllowAnyOfRoles(t *testing.T) {
	auth := NewNoAuth(testConfig())
	handler := auth.AllowAnyOfRoles(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}), "admin")

	rec := serve(t, handler, "")
	assert.Equal(t, http.StatusTeapot, rec.Code)
}

func TestInternalAuth_AllowAnyOfRoles_Disabled(t *testing.T) {
	cfg := testConfig()
	cfg.Auth.Enabled = false
	auth := NewInternalAuth(cfg, NewJWTUtil("test-secret", 24))

	handler := auth.AllowAnyOfRoles(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}), "admin")

	rec := serve(t, handler, "")
	assert.Equal(t, http.StatusTeapot, rec.Code)
}
