// Package middleware provides HTTP middleware for the management API.
package middleware

import (
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

// AuthConfig configures the auth middleware.
type AuthConfig struct {
	JWTSecret  string
	AdminToken string
}

// JWTAuth returns middleware that requires a valid JWT or admin token.
func JWTAuth(cfg AuthConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := extractBearer(r.Header.Get("Authorization"))
			if token == "" {
				unauthorized(w, "missing authorization")
				return
			}
			if cfg.AdminToken != "" && token == cfg.AdminToken {
				// Admin token accepted directly.
				next.ServeHTTP(w, r)
				return
			}
			if cfg.JWTSecret != "" {
				if _, err := jwt.Parse(token, func(t *jwt.Token) (interface{}, error) {
					if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
						return nil, jwt.ErrSignatureInvalid
					}
					return []byte(cfg.JWTSecret), nil
				}); err == nil {
					next.ServeHTTP(w, r)
					return
				}
			}
			unauthorized(w, "invalid token")
		})
	}
}

func extractBearer(header string) string {
	if header == "" {
		return ""
	}
	if strings.HasPrefix(header, "Bearer ") {
		return strings.TrimPrefix(header, "Bearer ")
	}
	return header
}

func unauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"error":"unauthorized","message":"` + msg + `"}`))
}
