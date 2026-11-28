package integration

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"library-management-api/internal/apperr"
	"library-management-api/internal/auth"
	"library-management-api/internal/config"
	"library-management-api/internal/database"
	"library-management-api/internal/models"
	"library-management-api/internal/router"
	"library-management-api/internal/services"
)

func testConfig(t *testing.T) database.Config {
	t.Helper()
	dir, _ := os.Getwd()
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("не найден go.mod")
		}
		dir = parent
	}
	if err := config.LoadDotEnv(filepath.Join(dir, ".env")); err != nil {
		t.Fatal(err)
	}
	cfg := database.ConfigFromEnv()
	cfg.Name = os.Getenv("TEST_DB_NAME")
	if cfg.Name == "" {
		cfg.Name = "library_test"
	}
	if !strings.HasSuffix(cfg.Name, "_test") {
		t.Fatalf("TEST_DB_NAME=%q должна оканчиваться на _test: тесты очищают таблицы", cfg.Name)
	}
	if cfg.Password == "" {
		t.Skip("DB_PASSWORD не задан, интеграционные тесты PostgreSQL пропущены")
	}
	return cfg
}

func openDB(t *testing.T, cfg database.Config) *sql.DB {
	t.Helper()
	db, err := database.Open(context.Background(), cfg)
	if err != nil {
		t.Skipf("PostgreSQL недоступен: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func setup(t *testing.T) (*sql.DB, database.Config) {
	t.Helper()
	cfg := testConfig(t)
	db := openDB(t, cfg)
	ctx := context.Background()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "TRUNCATE loans, readers, books, users RESTART IDENTITY CASCADE"); err != nil {
		t.Fatal(err)
	}
	return db, cfg
}

func mustBook(t *testing.T, db *sql.DB, title string, copies int) *models.Book {
	t.Helper()
	b, err := services.NewBookService(db).Create(context.Background(),
		models.BookInput{Title: title, Author: "Robert Martin", Year: 2008, Genre: "IT", TotalCopies: copies})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustReader(t *testing.T, db *sql.DB, email string, active bool) *models.Reader {
	t.Helper()
	r, err := services.NewReaderService(db).Create(context.Background(),
		models.ReaderInput{FirstName: "Test", LastName: "Reader", Email: email, Age: 20, IsActive: &active})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func errCode(err error) string {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return fmt.Sprint(err)
}

func available(t *testing.T, db *sql.DB, bookID int) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT available_copies FROM books WHERE id = $1", bookID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func countLoans(t *testing.T, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT count(*) FROM loans").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBookCRUDPersistsAfterReconnect(t *testing.T) {
	db, cfg := setup(t)
	ctx := context.Background()
	books := services.NewBookService(db)
	book := mustBook(t, db, "Чистый код", 3)
	if _, err := books.Update(ctx, book.ID, models.BookInput{Title: "Чистый код, 2-е изд.", Author: "Robert Martin", Year: 2009, Genre: "IT", TotalCopies: 5}); err != nil {
		t.Fatal(err)
	}
	db.Close()

	reopened := openDB(t, cfg)
	got, err := services.NewBookService(reopened).GetByID(ctx, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Чистый код, 2-е изд." || got.TotalCopies != 5 || got.AvailableCopies != 5 {
		t.Fatalf("после переподключения: %+v", got)
	}
	if err := services.NewBookService(reopened).Delete(ctx, book.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := services.NewBookService(reopened).GetByID(ctx, book.ID); errCode(err) != "BOOK_NOT_FOUND" {
		t.Fatalf("после удаления: %v", err)
	}
}

func TestUniqueEmailAndForeignKeyRules(t *testing.T) {
	db, _ := setup(t)
	ctx := context.Background()
	reader := mustReader(t, db, "user@example.com", true)
	_, err := services.NewReaderService(db).Create(ctx,
		models.ReaderInput{FirstName: "Copy", LastName: "Cat", Email: "USER@example.com", Age: 30})
	if errCode(err) != "EMAIL_ALREADY_EXISTS" {
		t.Fatalf("повторный email: %v", err)
	}
	if _, err := db.Exec("INSERT INTO loans (book_id, reader_id, due_date) VALUES (999, $1, now() + interval '1 day')", reader.ID); err == nil {
		t.Fatal("внешний ключ book_id не сработал")
	}
	book := mustBook(t, db, "Check", 1)
	if _, err := db.Exec("UPDATE books SET available_copies = 5 WHERE id = $1", book.ID); err == nil {
		t.Fatal("CHECK available_copies <= total_copies не сработал")
	}
}

func TestBorrowRollsBackWhenLoanInsertFails(t *testing.T) {
	db, _ := setup(t)
	ctx := context.Background()
	book := mustBook(t, db, "Rollback", 2)
	reader := mustReader(t, db, "rb@example.com", true)
	if _, err := db.Exec(`CREATE OR REPLACE FUNCTION test_fail_loan() RETURNS trigger AS $$
		BEGIN RAISE EXCEPTION 'loan insert disabled for test'; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER test_fail_loan BEFORE INSERT ON loans FOR EACH ROW EXECUTE FUNCTION test_fail_loan();`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DROP TRIGGER IF EXISTS test_fail_loan ON loans; DROP FUNCTION IF EXISTS test_fail_loan()")
	})

	if _, err := services.NewLoanService(db).Borrow(ctx, models.LoanInput{BookID: book.ID, ReaderID: reader.ID}); err == nil {
		t.Fatal("ожидалась ошибка вставки выдачи")
	}
	if n := available(t, db, book.ID); n != 2 {
		t.Fatalf("ROLLBACK не выполнен: available_copies = %d, ожидалось 2", n)
	}
	if n := countLoans(t, db); n != 0 {
		t.Fatalf("осталось %d выдач", n)
	}
}

func TestConcurrentBorrowOfLastCopy(t *testing.T) {
	db, _ := setup(t)
	book := mustBook(t, db, "Last copy", 1)
	const workers = 10
	readers := make([]*models.Reader, workers)
	for i := range readers {
		readers[i] = mustReader(t, db, fmt.Sprintf("r%d@example.com", i), true)
	}
	loans := services.NewLoanService(db)
	var wg sync.WaitGroup
	results := make(chan error, workers)
	start := make(chan struct{})
	for _, r := range readers {
		wg.Add(1)
		go func(readerID int) {
			defer wg.Done()
			<-start
			_, err := loans.Borrow(context.Background(), models.LoanInput{BookID: book.ID, ReaderID: readerID})
			results <- err
		}(r.ID)
	}
	close(start)
	wg.Wait()
	close(results)
	ok, notAvailable := 0, 0
	for err := range results {
		switch {
		case err == nil:
			ok++
		case errCode(err) == "BOOK_NOT_AVAILABLE":
			notAvailable++
		default:
			t.Errorf("неожиданная ошибка: %v", err)
		}
	}
	if ok != 1 || notAvailable != workers-1 || available(t, db, book.ID) != 0 || countLoans(t, db) != 1 {
		t.Fatalf("успешных %d, отказов %d, available=%d, loans=%d", ok, notAvailable, available(t, db, book.ID), countLoans(t, db))
	}
}

func TestBusinessRulesAndStatistics(t *testing.T) {
	db, _ := setup(t)
	ctx := context.Background()
	loans := services.NewLoanService(db)
	book := mustBook(t, db, "Rules", 10)
	reader := mustReader(t, db, "rules@example.com", true)
	inactive := mustReader(t, db, "sleep@example.com", false)

	if _, err := loans.Borrow(ctx, models.LoanInput{BookID: book.ID, ReaderID: inactive.ID}); errCode(err) != "READER_INACTIVE" {
		t.Fatalf("неактивный читатель: %v", err)
	}
	var first *models.Loan
	for i := 0; i < services.MaxActiveLoans; i++ {
		l, err := loans.Borrow(ctx, models.LoanInput{BookID: book.ID, ReaderID: reader.ID})
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = l
		}
	}
	if _, err := loans.Borrow(ctx, models.LoanInput{BookID: book.ID, ReaderID: reader.ID}); errCode(err) != "LOAN_LIMIT_EXCEEDED" {
		t.Fatalf("лимит 5 выдач: %v", err)
	}
	if err := services.NewBookService(db).Delete(ctx, book.ID); errCode(err) != "BOOK_HAS_ACTIVE_LOANS" {
		t.Fatalf("удаление книги с выдачами: %v", err)
	}
	if err := services.NewReaderService(db).Delete(ctx, reader.ID); errCode(err) != "READER_HAS_ACTIVE_LOANS" {
		t.Fatalf("удаление читателя с выдачами: %v", err)
	}
	if _, err := loans.Return(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := loans.Return(ctx, first.ID); errCode(err) != "LOAN_ALREADY_RETURNED" {
		t.Fatalf("повторный возврат: %v", err)
	}
	if _, err := db.Exec("UPDATE loans SET borrowed_at = now() - interval '20 days', due_date = now() - interval '6 days' WHERE id = 2"); err != nil {
		t.Fatal(err)
	}

	stats, err := loans.Statistics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalBooks != 1 || stats.TotalCopies != 10 || stats.AvailableCopies != 6 || stats.AvailabilityPercent != 60 {
		t.Fatalf("экземпляры: %+v", stats)
	}
	if stats.TotalReaders != 2 || stats.ActiveLoans != 4 || stats.OverdueLoans != 1 {
		t.Fatalf("читатели/выдачи: %+v", stats)
	}
	if len(stats.TopBooks) != 1 || stats.TopBooks[0].Loans != 5 {
		t.Fatalf("топ книг: %+v", stats.TopBooks)
	}
	total := 0
	for _, m := range stats.LoansByMonth {
		total += m.Loans
	}
	if len(stats.LoansByMonth) != 12 || total < 4 {
		t.Fatalf("по месяцам: %+v", stats.LoansByMonth)
	}
}

func TestSQLInjectionIsHarmless(t *testing.T) {
	db, _ := setup(t)
	mustBook(t, db, "Безопасная книга", 1)
	books := services.NewBookService(db)
	for _, payload := range []string{"' OR 1=1 --", "'; DROP TABLE books; --", "%"} {
		found, err := books.Search(context.Background(), models.BookFilter{Author: payload})
		if err != nil {
			t.Fatalf("%q: %v", payload, err)
		}
		if len(found) != 0 {
			t.Fatalf("%q вернул %d книг", payload, len(found))
		}
	}
	all, err := books.GetAll(context.Background())
	if err != nil || len(all) != 1 {
		t.Fatalf("таблица books повреждена: %v, %d", err, len(all))
	}
}

func TestHTTPAuthFlowWithRoles(t *testing.T) {
	db, _ := setup(t)
	h := router.New(db, auth.NewTokenManager("integration-secret-integration-secret", time.Hour))
	call := func(method, url, token, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, url, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var env map[string]any
		json.Unmarshal(rec.Body.Bytes(), &env)
		return rec.Code, env
	}
	login := func() string {
		code, env := call("POST", "/api/auth/login", "", `{"email":"boss@example.com","password":"Passw0rd!"}`)
		if code != 200 {
			t.Fatalf("login: %d %v", code, env)
		}
		return env["result"].(map[string]any)["accessToken"].(string)
	}

	if code, env := call("POST", "/api/auth/register", "", `{"username":"boss","email":"boss@example.com","password":"Passw0rd!"}`); code != 201 {
		t.Fatalf("register: %d %v", code, env)
	}
	if code, _ := call("POST", "/api/auth/register", "", `{"username":"boss2","email":"BOSS@example.com","password":"Passw0rd!"}`); code != 409 {
		t.Fatalf("повторный email: %d", code)
	}
	if code, _ := call("POST", "/api/auth/login", "", `{"email":"boss@example.com","password":"wrong-password"}`); code != 401 {
		t.Fatalf("неверный пароль: %d", code)
	}
	var stored string
	db.QueryRow("SELECT password_hash FROM users WHERE username = 'boss'").Scan(&stored)
	if !strings.HasPrefix(stored, "$2a$") || strings.Contains(stored, "Passw0rd!") {
		t.Fatalf("пароль хранится не как bcrypt-хеш: %q", stored)
	}

	user := login()
	if code, _ := call("GET", "/api/books", user, ""); code != 200 {
		t.Fatalf("USER GET books: %d", code)
	}
	book := `{"title":"Go","author":"Pike","year":2015,"genre":"IT","totalCopies":1}`
	if code, _ := call("POST", "/api/books", user, book); code != 403 {
		t.Fatalf("USER POST books: %d", code)
	}

	db.Exec("UPDATE users SET role = 'ADMIN' WHERE username = 'boss'")
	admin := login()
	if code, env := call("POST", "/api/books", admin, book); code != 201 {
		t.Fatalf("ADMIN POST books: %d %v", code, env)
	}
	code, env := call("GET", "/api/auth/me", admin, "")
	if code != 200 || env["result"].(map[string]any)["role"] != "ADMIN" {
		t.Fatalf("me: %d %v", code, env)
	}
	if _, ok := env["result"].(map[string]any)["passwordHash"]; ok {
		t.Fatal("/api/auth/me раскрывает хеш пароля")
	}
}
