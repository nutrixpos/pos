package auth

import (
	"net/http"

	"github.com/nutrixpos/pos/common/config"
	"github.com/nutrixpos/pos/modules/auth/middlewares"
)

// UserIDFromContext returns the authenticated user id from the request
// context, or "0" when authentication is disabled or no claims are present.
func UserIDFromContext(config config.Config, r *http.Request) string {
	if config.Auth.Enabled {
		if claims, ok := r.Context().Value(middlewares.AuthContextKey).(*middlewares.Claims); ok {
			return claims.UserID
		}
	}
	return "0"
}
