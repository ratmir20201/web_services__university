package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const secret = "test-secret-test-secret-test-secret-123"

func TestTokenContainsUserIDRoleAndExpiry(t *testing.T) {
	m := NewTokenManager(secret, time.Hour)
	raw, expires, err := m.Generate(42, "admin", "ADMIN")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := m.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := claims.UserID()
	if id != 42 || claims.Role != "ADMIN" || !claims.ExpiresAt.Time.Equal(expires.Truncate(time.Second)) {
		t.Fatalf("неверные claims: %+v", claims)
	}
}

func TestExpiredTokenRejected(t *testing.T) {
	past := NewTokenManagerWithClock(secret, time.Minute, func() time.Time { return time.Now().Add(-2 * time.Hour) })
	raw, _, err := past.Generate(1, "u", "USER")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewTokenManager(secret, time.Hour).Parse(raw); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("ожидалась ErrTokenExpired, получено %v", err)
	}
}

func TestForgedTokensRejected(t *testing.T) {
	m := NewTokenManager(secret, time.Hour)
	other, _, _ := NewTokenManager(strings.Repeat("x", 40), time.Hour).Generate(1, "u", "ADMIN")
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"sub": "1", "role": "ADMIN", "iss": issuer, "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	for name, raw := range map[string]string{"чужой ключ": other, "alg=none": none, "мусор": "abc.def.ghi"} {
		if _, err := m.Parse(raw); !errors.Is(err, ErrTokenInvalid) {
			t.Errorf("%s: ожидалась ErrTokenInvalid, получено %v", name, err)
		}
	}
}
