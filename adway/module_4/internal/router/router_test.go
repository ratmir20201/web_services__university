package router

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"library-management-api/internal/auth"
)

const secret = "router-test-secret-router-test-secret"

type envelope struct {
	StatusCode int             `json:"statusCode"`
	IsSuccess  bool            `json:"isSuccess"`
	Result     json.RawMessage `json:"result"`
	ErrorCode  *string         `json:"errorCode"`
}

func newHandler(t *testing.T) http.Handler {
	t.Helper()
	db, err := sql.Open("pgx", "postgres://nobody:nothing@127.0.0.1:1/none?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return New(db, auth.NewTokenManager(secret, time.Hour))
}

func token(t *testing.T, role string) string {
	t.Helper()
	raw, _, err := auth.NewTokenManager(secret, time.Hour).Generate(1, "tester", role)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func do(t *testing.T, h http.Handler, method, url, bearer, body string) (*httptest.ResponseRecorder, envelope) {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("ответ не JSON: %s", rec.Body.String())
	}
	return rec, env
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, env envelope, status int, code string) {
	t.Helper()
	if rec.Code != status || env.StatusCode != status {
		t.Fatalf("ожидался %d, получено %d: %s", status, rec.Code, rec.Body.String())
	}
	if code != "" && (env.ErrorCode == nil || *env.ErrorCode != code) {
		t.Fatalf("ожидался errorCode %s: %s", code, rec.Body.String())
	}
}

func TestHealthIsPublic(t *testing.T) {
	rec, env := do(t, newHandler(t), http.MethodGet, "/api/health", "", "")
	expect(t, rec, env, http.StatusOK, "")
}

func TestHealthDBReports503WithoutSecrets(t *testing.T) {
	rec, env := do(t, newHandler(t), http.MethodGet, "/api/health/db", "", "")
	expect(t, rec, env, http.StatusServiceUnavailable, "DB_UNAVAILABLE")
	if strings.Contains(rec.Body.String(), "nobody") || strings.Contains(rec.Body.String(), "127.0.0.1") {
		t.Fatalf("ответ раскрывает реквизиты БД: %s", rec.Body.String())
	}
}

func TestProtectedRouteRequiresValidToken(t *testing.T) {
	h := newHandler(t)
	rec, env := do(t, h, http.MethodGet, "/api/books", "", "")
	expect(t, rec, env, http.StatusUnauthorized, "MISSING_TOKEN")

	rec, env = do(t, h, http.MethodGet, "/api/books", "not.a.jwt", "")
	expect(t, rec, env, http.StatusUnauthorized, "INVALID_TOKEN")

	expired, _, _ := auth.NewTokenManagerWithClock(secret, time.Minute,
		func() time.Time { return time.Now().Add(-time.Hour) }).Generate(1, "old", "ADMIN")
	rec, env = do(t, h, http.MethodGet, "/api/books", expired, "")
	expect(t, rec, env, http.StatusUnauthorized, "TOKEN_EXPIRED")
}

func TestUserRoleCannotModify(t *testing.T) {
	h := newHandler(t)
	user := token(t, "USER")
	cases := []struct{ method, url string }{
		{http.MethodPost, "/api/books"},
		{http.MethodPut, "/api/books/1"},
		{http.MethodDelete, "/api/books/1"},
		{http.MethodGet, "/api/readers"},
		{http.MethodPost, "/api/loans"},
		{http.MethodGet, "/api/statistics"},
	}
	for _, c := range cases {
		rec, env := do(t, h, c.method, c.url, user, `{}`)
		expect(t, rec, env, http.StatusForbidden, "FORBIDDEN")
	}
}

func TestUnknownRouteAndMethod(t *testing.T) {
	h := newHandler(t)
	rec, env := do(t, h, http.MethodGet, "/api/unknown", "", "")
	expect(t, rec, env, http.StatusNotFound, "ROUTE_NOT_FOUND")

	rec, env = do(t, h, http.MethodPatch, "/api/books", "", "")
	expect(t, rec, env, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED")
	if rec.Header().Get("Allow") == "" {
		t.Fatal("нет заголовка Allow")
	}
}

func TestDatabaseOutageReturns503(t *testing.T) {
	rec, env := do(t, newHandler(t), http.MethodGet, "/api/books", token(t, "USER"), "")
	expect(t, rec, env, http.StatusServiceUnavailable, "DB_UNAVAILABLE")
}
