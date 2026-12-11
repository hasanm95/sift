package auth

import (
	"context"

	"github.com/go-chi/jwtauth/v5"
)

// UserIDFromContext returns the authenticated user's ID from the request
func UserIDFromContext(ctx context.Context) (int64, bool) {
	_, claims, err := jwtauth.FromContext(ctx)
	if err != nil {
		return 0, false
	}

	if id, ok := claims["user_id"].(float64); ok && id > 0 {
		return int64(id), true
	}

	return 0, false
}
