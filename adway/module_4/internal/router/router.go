package router

import (
	"database/sql"
	"net/http"

	"library-management-api/internal/auth"
	"library-management-api/internal/handlers"
	"library-management-api/internal/middleware"
	"library-management-api/internal/models"
	"library-management-api/internal/services"
)

func New(db *sql.DB, tokens *auth.TokenManager) http.Handler {
	health := handlers.NewHealthHandler(services.NewHealthService(db))
	authH := handlers.NewAuthHandler(services.NewAuthService(db, tokens))
	books := handlers.NewBookHandler(services.NewBookService(db))
	readers := handlers.NewReaderHandler(services.NewReaderService(db))
	loans := handlers.NewLoanHandler(services.NewLoanService(db))

	authenticate := middleware.Authenticate(tokens)
	allow := func(roles ...string) func(http.HandlerFunc) http.Handler {
		requireRole := middleware.RequireRole(roles...)
		return func(h http.HandlerFunc) http.Handler { return authenticate(requireRole(h)) }
	}
	anyUser := allow(models.RoleUser, models.RoleAdmin)
	admin := allow(models.RoleAdmin)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", health.App)
	mux.HandleFunc("GET /api/health/db", health.DB)
	mux.HandleFunc("POST /api/auth/register", authH.Register)
	mux.HandleFunc("POST /api/auth/login", authH.Login)

	mux.Handle("GET /api/auth/me", anyUser(authH.Me))

	mux.Handle("GET /api/books", anyUser(books.List))
	mux.Handle("GET /api/books/search", anyUser(books.Search))
	mux.Handle("GET /api/books/{id}", anyUser(books.Get))
	mux.Handle("POST /api/books", admin(books.Create))
	mux.Handle("PUT /api/books/{id}", admin(books.Update))
	mux.Handle("DELETE /api/books/{id}", admin(books.Delete))

	mux.Handle("GET /api/readers", admin(readers.List))
	mux.Handle("GET /api/readers/{id}", admin(readers.Get))
	mux.Handle("POST /api/readers", admin(readers.Create))
	mux.Handle("PUT /api/readers/{id}", admin(readers.Update))
	mux.Handle("DELETE /api/readers/{id}", admin(readers.Delete))
	mux.Handle("GET /api/readers/{id}/loans", admin(readers.Loans))

	mux.Handle("GET /api/loans", admin(loans.List))
	mux.Handle("GET /api/loans/active", admin(loans.Active))
	mux.Handle("GET /api/loans/{id}", admin(loans.Get))
	mux.Handle("POST /api/loans", admin(loans.Borrow))
	mux.Handle("PUT /api/loans/{id}/return", admin(loans.Return))

	mux.Handle("GET /api/statistics", admin(loans.Statistics))

	notAllowed := map[string]string{
		"/api/health":             "GET",
		"/api/health/db":          "GET",
		"/api/auth/register":      "POST",
		"/api/auth/login":         "POST",
		"/api/auth/me":            "GET",
		"/api/books":              "GET, POST",
		"/api/books/{id}":         "GET, PUT, DELETE",
		"/api/readers":            "GET, POST",
		"/api/readers/{id}":       "GET, PUT, DELETE",
		"/api/readers/{id}/loans": "GET",
		"/api/loans":              "GET, POST",
		"/api/loans/{id}":         "GET",
		"/api/loans/{id}/return":  "PUT",
		"/api/statistics":         "GET",
	}
	for pattern, allowed := range notAllowed {
		mux.HandleFunc(pattern, handlers.MethodNotAllowed(allowed))
	}
	mux.HandleFunc("/", handlers.NotFound)

	return middleware.Recover(middleware.Logging(mux))
}
