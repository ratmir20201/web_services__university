package services

import (
	"testing"

	"library-management-api/internal/models"
	"library-management-api/internal/repository"
)

func TestCopiesAndAvailability(t *testing.T) {
	book := models.Book{TotalCopies: 2, AvailableCopies: 1}
	if err := takeCopy(&book); err != nil || book.AvailableCopies != 0 {
		t.Fatalf("takeCopy: %v, available=%d", err, book.AvailableCopies)
	}
	if err := takeCopy(&book); err == nil {
		t.Fatal("ожидалась ошибка BOOK_NOT_AVAILABLE")
	}
	returnCopy(&book)
	returnCopy(&book)
	returnCopy(&book)
	if book.AvailableCopies != 2 {
		t.Fatalf("returnCopy не должен превышать TotalCopies: %d", book.AvailableCopies)
	}
	if p := availabilityPercent(2, 3); p != 66.7 {
		t.Fatalf("availabilityPercent(2,3) = %v", p)
	}
}

func TestPasswordHashingAndValidation(t *testing.T) {
	hash, err := HashPassword("Secret123!")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "Secret123!" || !CheckPassword(hash, "Secret123!") || CheckPassword(hash, "wrong-pass") {
		t.Fatal("bcrypt-хеш работает неверно")
	}
	bad := []models.RegisterInput{
		{Username: "ab", Email: "a@b.kz", Password: "longpassword"},
		{Username: "valid_user", Email: "bad-email", Password: "longpassword"},
		{Username: "valid_user", Email: "a@b.kz", Password: "short"},
		{Username: "drop table;", Email: "a@b.kz", Password: "longpassword"},
	}
	for _, in := range bad {
		if validateRegistration(in) == nil {
			t.Errorf("ожидалась ошибка валидации для %+v", in)
		}
	}
}

func TestSearchFilterIsParameterized(t *testing.T) {
	where, args := repository.BuildBookFilter(models.BookFilter{Author: "' OR 1=1 --", Genre: "IT", Year: 2008})
	if want := ` WHERE author ILIKE $1 ESCAPE '\' AND lower(genre) = lower($2) AND year = $3`; where != want {
		t.Fatalf("WHERE = %q", where)
	}
	if len(args) != 3 || args[0] != `%' OR 1=1 --%` {
		t.Fatalf("аргументы: %#v", args)
	}
	if p := repository.LikePattern("50%_off"); p != `%50\%\_off%` {
		t.Fatalf("LikePattern не экранирует спецсимволы: %q", p)
	}
}
