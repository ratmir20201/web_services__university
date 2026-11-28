package services

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"library-management-api/internal/apperr"
	"library-management-api/internal/models"
	"library-management-api/internal/repository"
)

type BookService struct {
	db    *sql.DB
	books repository.BookRepository
	loans repository.LoanRepository
}

func NewBookService(db *sql.DB) *BookService {
	return &BookService{db: db}
}

func (s *BookService) GetAll(ctx context.Context) ([]models.Book, error) {
	return s.Search(ctx, models.BookFilter{})
}

func (s *BookService) Search(ctx context.Context, filter models.BookFilter) ([]models.Book, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	books, err := s.books.List(ctx, s.db, filter)
	return books, dbError(err)
}

func (s *BookService) GetByID(ctx context.Context, id int) (*models.Book, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	book, err := s.books.Get(ctx, s.db, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, bookNotFound()
	}
	if err != nil {
		return nil, dbError(err)
	}
	return &book, nil
}

func (s *BookService) Create(ctx context.Context, in models.BookInput) (*models.Book, error) {
	if err := validateBook(in); err != nil {
		return nil, err
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	var book models.Book
	applyBookInput(&book, in)
	book.AvailableCopies = in.TotalCopies
	if err := s.books.Create(ctx, s.db, &book); err != nil {
		return nil, dbError(err)
	}
	return &book, nil
}

func (s *BookService) Update(ctx context.Context, id int, in models.BookInput) (*models.Book, error) {
	if err := validateBook(in); err != nil {
		return nil, err
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	var book models.Book
	err := inTx(ctx, s.db, nil, func(tx *sql.Tx) error {
		var err error
		book, err = s.books.GetForUpdate(ctx, tx, id)
		if errors.Is(err, repository.ErrNotFound) {
			return bookNotFound()
		}
		if err != nil {
			return err
		}
		onLoan := book.TotalCopies - book.AvailableCopies
		if in.TotalCopies < onLoan {
			return apperr.Conflict("COPIES_IN_USE", "Нельзя сделать экземпляров меньше, чем сейчас выдано")
		}
		applyBookInput(&book, in)
		book.AvailableCopies = in.TotalCopies - onLoan
		return s.books.Update(ctx, tx, &book)
	})
	if err != nil {
		return nil, err
	}
	return &book, nil
}

func (s *BookService) Delete(ctx context.Context, id int) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	return inTx(ctx, s.db, nil, func(tx *sql.Tx) error {
		if _, err := s.books.GetForUpdate(ctx, tx, id); errors.Is(err, repository.ErrNotFound) {
			return bookNotFound()
		} else if err != nil {
			return err
		}
		active, err := s.loans.HasActiveByBook(ctx, tx, id)
		if err != nil {
			return err
		}
		if active {
			return apperr.Conflict("BOOK_HAS_ACTIVE_LOANS", "У книги есть активные выдачи")
		}
		return s.books.Delete(ctx, tx, id)
	})
}

func validateBook(in models.BookInput) error {
	switch {
	case strings.TrimSpace(in.Title) == "":
		return apperr.BadRequest("VALIDATION_ERROR", "Поле title обязательно")
	case strings.TrimSpace(in.Author) == "":
		return apperr.BadRequest("VALIDATION_ERROR", "Поле author обязательно")
	case strings.TrimSpace(in.Genre) == "":
		return apperr.BadRequest("VALIDATION_ERROR", "Поле genre обязательно")
	case in.Year < 1 || in.Year > time.Now().Year():
		return apperr.BadRequest("VALIDATION_ERROR", "Некорректный год издания")
	case in.TotalCopies < 1:
		return apperr.BadRequest("VALIDATION_ERROR", "totalCopies должно быть больше 0")
	}
	return nil
}

func applyBookInput(book *models.Book, in models.BookInput) {
	book.Title = strings.TrimSpace(in.Title)
	book.Author = strings.TrimSpace(in.Author)
	book.Year = in.Year
	book.Genre = strings.TrimSpace(in.Genre)
	book.TotalCopies = in.TotalCopies
}

func bookNotFound() error {
	return apperr.NotFound("BOOK_NOT_FOUND", "Книга не найдена")
}
