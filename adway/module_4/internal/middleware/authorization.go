package middleware

import (
	"net/http"
	"slices"

	"library-management-api/internal/response"
)

func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := IdentityFrom(r.Context())
			if !ok {
				unauthorized(w, "MISSING_TOKEN", "Требуется авторизация")
				return
			}
			if !slices.Contains(roles, id.Role) {
				response.Fail(w, http.StatusForbidden, "FORBIDDEN", "Недостаточно прав для этой операции")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
