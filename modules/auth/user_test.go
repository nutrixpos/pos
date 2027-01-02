package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nutrixpos/pos/common/config"
	"github.com/nutrixpos/pos/modules/auth/middlewares"
	"github.com/stretchr/testify/assert"
)

func TestUserIDFromContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	assert.Equal(t, "0", UserIDFromContext(config.Config{}, req))

	authReq := req.WithContext(context.WithValue(req.Context(), middlewares.AuthContextKey, &middlewares.Claims{UserID: "user-42"}))
	cfg := config.Config{}
	cfg.Auth.Enabled = true
	assert.Equal(t, "user-42", UserIDFromContext(cfg, authReq))
}
