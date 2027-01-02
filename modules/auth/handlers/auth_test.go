package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nutrixpos/pos/internal/testutil"
	"github.com/nutrixpos/pos/modules/auth/models"
	"github.com/nutrixpos/pos/modules/core/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/mongo"
)

func authTestCollection(t *testing.T, env *testutil.TestEnv) *mongo.Collection {
	t.Helper()
	return env.Client.Database(env.Config.Databases[0].Database).Collection("users")
}

func registerRequest(t *testing.T, h *AuthHandler, username string) *httptest.ResponseRecorder {
	t.Helper()

	body, err := json.Marshal(models.RegisterRequest{
		Username: username,
		Email:    username + "@example.com",
		Password: "secret-password",
	})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Register(rec, req)
	return rec
}

func TestRegisterFirstUserGetsSuperuser(t *testing.T) {
	env := testutil.NewTestEnv(t, testutil.BackendFromEnv())
	env.Config.Auth.JWTSecret = "test-secret"
	env.Config.Auth.JWTExpireHrs = 1

	h := NewAuthHandler(env.Config, env.Logger, authTestCollection(t, env))
	rec := registerRequest(t, h, "admin")

	require.Equal(t, http.StatusOK, rec.Code)
	var response models.LoginResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	assert.Equal(t, []string{"superuser"}, response.User.Roles)
}

func TestRegisterDuringUserRestoreDoesNotGetSuperuser(t *testing.T) {
	env := testutil.NewTestEnv(t, testutil.BackendFromEnv())
	env.Config.Auth.JWTSecret = "test-secret"
	env.Config.Auth.JWTExpireHrs = 1

	count, err := authTestCollection(t, env).CountDocuments(context.Background(), map[string]interface{}{})
	require.NoError(t, err)
	require.Zero(t, count)

	done := services.BeginUserRestore()
	rec := registerRequest(t, NewAuthHandler(env.Config, env.Logger, authTestCollection(t, env)), "cashier")
	done()

	require.Equal(t, http.StatusOK, rec.Code)
	var response models.LoginResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	assert.Equal(t, []string{"cashier"}, response.User.Roles)
}
