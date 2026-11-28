package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"library-management-api/internal/auth"
	"library-management-api/internal/response"
)

type Identity struct {
	UserID   int
	Username string
	Role     string
}

type identityKey struct{}

func IdentityFrom(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(identityKey{}).(Identity)
	return id, ok
}

func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, id)
}

func Authenticate(tokens *auth.TokenManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := bearerToken(r)
			if !ok {
				unauthorized(w, "MISSING_TOKEN", "Требуется заголовок Authorization: Bearer <token>")
				return
			}
			claims, err := tokens.Parse(raw)
			if errors.Is(err, auth.ErrTokenExpired) {
				unauthorized(w, "TOKEN_EXPIRED", "Срок действия токена истёк")
				return
			}
			if err != nil {
				unauthorized(w, "INVALID_TOKEN", "Недействительный токен")
				return
			}
			userID, _ := claims.UserID()
			ctx := WithIdentity(r.Context(), Identity{UserID: userID, Username: claims.Username, Role: claims.Role})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func bearerToken(r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
		return "", false
	}
	return strings.TrimSpace(token), true
}

func unauthorized(w http.ResponseWriter, code, message string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="library"`)
	response.Fail(w, http.StatusUnauthorized, code, message)
}
