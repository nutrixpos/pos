package middlewares

import (
	"context"
	"net/http"

	"github.com/nutrixpos/pos/common/config"
)

type IAuthService interface {
	AllowAuthenticated(next http.Handler) http.Handler
	AllowAnyOfRoles(next http.Handler, roles ...string) http.Handler
}

type authContextKey struct{}

// AuthContextKey is the context key under which authentication data is stored:
// a *Claims for internal JWT auth.
var AuthContextKey authContextKey

type NoAuth struct {
	Config config.Config
}

func NewNoAuth(conf config.Config) *NoAuth {
	return &NoAuth{Config: conf}
}

func (na *NoAuth) AllowAuthenticated(next http.Handler) http.Handler {
	return next
}

func (na *NoAuth) AllowAnyOfRoles(next http.Handler, roles ...string) http.Handler {
	return next
}

type InternalAuth struct {
	JWTUtil *JWTUtil
	Config  config.Config
}

func NewInternalAuth(conf config.Config, jwtUtil *JWTUtil) *InternalAuth {
	return &InternalAuth{
		JWTUtil: jwtUtil,
		Config:  conf,
	}
}

func (ia *InternalAuth) AllowAuthenticated(next http.Handler) http.Handler {
	if !ia.Config.Auth.Enabled {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "no authorization header found", http.StatusForbidden)
			return
		}

		token := authHeader
		if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
			token = authHeader[7:]
		}

		claims, err := ia.JWTUtil.ValidateToken(token)
		if err != nil {
			http.Error(w, "invalid token", http.StatusForbidden)
			return
		}

		r = r.WithContext(context.WithValue(r.Context(), AuthContextKey, claims))
		next.ServeHTTP(w, r)
	})
}

func (ia *InternalAuth) AllowAnyOfRoles(next http.Handler, roles ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ia.Config.Auth.Enabled {
			next.ServeHTTP(w, r)
			return
		}

		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "no authorization header found", http.StatusForbidden)
			return
		}

		token := authHeader
		if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
			token = authHeader[7:]
		}

		claims, err := ia.JWTUtil.ValidateToken(token)
		if err != nil {
			http.Error(w, "invalid token", http.StatusUnauthorized)
			return
		}

		for _, userRole := range claims.Roles {
			if userRole == "superuser" {
				r = r.WithContext(context.WithValue(r.Context(), AuthContextKey, claims))
				next.ServeHTTP(w, r)
				return
			}
		}

		for _, role := range roles {
			for _, userRole := range claims.Roles {
				if userRole == role {
					r = r.WithContext(context.WithValue(r.Context(), AuthContextKey, claims))
					next.ServeHTTP(w, r)
					return
				}
			}
		}

		http.Error(w, "insufficient permissions", http.StatusForbidden)
	})
}
