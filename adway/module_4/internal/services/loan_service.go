package services

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"library-management-api/internal/apperr"
	"library-management-api/internal/models"
	"library-management-api/internal/repository"
)

const (
	MaxActiveLoans  = 5
	DefaultLoanDays = 14
	MaxLoanDays     = 60
	TopBooksCount   = 3
)

var monthNames = [12]string{"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь",
	"Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь"}

type LoanService struct {
	db      *sql.DB
	books   repository.BookRepository
	readers repository.ReaderRepository
	loans   repository.LoanRepository
	now     func() time.Time
}

func NewLoanService(db *sql.DB) *LoanService {
	return &LoanService{db: db, now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }}
}

func (s *LoanService) GetAll(ctx context.Context) ([]models.Loan, error) {
	return s.list(ctx, repository.LoanFilter{})
}

func (s *LoanService) Active(ctx context.Context) ([]models.Loan, error) {
	return s.list(ctx, repository.LoanFilter{ActiveOnly: true})
}

func (s *LoanService) list(ctx context.Context, f repository.LoanFilter) ([]models.Loan, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	loans, err := s.loans.List(ctx, s.db, f)
	return loans, dbError(err)
}

func (s *LoanService) GetByID(ctx context.Context, id int) (*models.Loan, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	loan, err := s.loans.Get(ctx, s.db, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, loanNotFound()
	}
	if err != nil {
		return nil, dbError(err)
	}
	return &loan, nil
}

func (s *LoanService) Borrow(ctx context.Context, in models.LoanInput) (*models.Loan, error) {
	if in.BookID <= 0 || in.ReaderID <= 0 {
		return nil, apperr.BadRequest("VALIDATION_ERROR", "Поля bookId и readerId обязательны")
	}
	if in.Days == 0 {
		in.Days = DefaultLoanDays
	}
	if in.Days < 1 || in.Days > MaxLoanDays {
		return nil, apperr.BadRequest("VALIDATION_ERROR", "days должно быть от 1 до 60")
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()

	var loan models.Loan
	err := inTx(ctx, s.db, nil, func(tx *sql.Tx) error {
		book, err := s.books.GetForUpdate(ctx, tx, in.BookID)
		if errors.Is(err, repository.ErrNotFound) {
			return bookNotFound()
		}
		if err != nil {
			return err
		}
		reader, err := s.readers.GetForUpdate(ctx, tx, in.ReaderID)
		if errors.Is(err, repository.ErrNotFound) {
			return readerNotFound()
		}
		if err != nil {
			return err
		}
		if !reader.IsActive {
			return apperr.Conflict("READER_INACTIVE", "Читатель неактивен")
		}
		active, err := s.loans.CountActiveByReader(ctx, tx, reader.ID)
		if err != nil {
			return err
		}
		if active >= MaxActiveLoans {
			return apperr.Conflict("LOAN_LIMIT_EXCEEDED", "У читателя уже 5 активных выдач")
		}
		if err := takeCopy(&book); err != nil {
			return err
		}
		if err := s.books.SetAvailable(ctx, tx, book.ID, book.AvailableCopies); err != nil {
			return err
		}
		now := s.now()
		loan = models.Loan{BookID: book.ID, ReaderID: reader.ID, BorrowedAt: now, DueDate: now.AddDate(0, 0, in.Days)}
		return s.loans.Create(ctx, tx, &loan)
	})
	if err != nil {
		return nil, err
	}
	return &loan, nil
}

func (s *LoanService) Return(ctx context.Context, id int) (*models.Loan, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	var loan models.Loan
	err := inTx(ctx, s.db, nil, func(tx *sql.Tx) error {
		var err error
		loan, err = s.loans.GetForUpdate(ctx, tx, id)
		if errors.Is(err, repository.ErrNotFound) {
			return loanNotFound()
		}
		if err != nil {
			return err
		}
		if loan.IsReturned {
			return apperr.Conflict("LOAN_ALREADY_RETURNED", "Книга уже возвращена")
		}
		markReturned(&loan, s.now())
		if err := s.loans.MarkReturned(ctx, tx, &loan); err != nil {
			return err
		}
		book, err := s.books.GetForUpdate(ctx, tx, loan.BookID)
		if err != nil {
			return err
		}
		returnCopy(&book)
		return s.books.SetAvailable(ctx, tx, book.ID, book.AvailableCopies)
	})
	if err != nil {
		return nil, err
	}
	return &loan, nil
}

func (s *LoanService) Statistics(ctx context.Context) (*models.Statistics, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	now := s.now()
	var stats models.Statistics
	var byMonth [12]int
	opts := &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	err := inTx(ctx, s.db, opts, func(tx *sql.Tx) error {
		var err error
		if stats.TotalBooks, stats.TotalCopies, stats.AvailableCopies, err = s.books.Totals(ctx, tx); err != nil {
			return err
		}
		if stats.TotalReaders, err = s.readers.Count(ctx, tx); err != nil {
			return err
		}
		if stats.ActiveLoans, stats.OverdueLoans, err = s.loans.CountActiveAndOverdue(ctx, tx, now); err != nil {
			return err
		}
		if stats.TopBooks, err = s.loans.TopBooks(ctx, tx, TopBooksCount); err != nil {
			return err
		}
		byMonth, err = s.loans.CountByMonth(ctx, tx, now.Year())
		return err
	})
	if err != nil {
		return nil, err
	}
	stats.AvailabilityPercent = availabilityPercent(stats.AvailableCopies, stats.TotalCopies)
	stats.LoansByMonth = make([]models.MonthStat, 0, len(byMonth))
	for i, count := range byMonth {
		stats.LoansByMonth = append(stats.LoansByMonth, models.MonthStat{Month: monthNames[i], Loans: count})
	}
	return &stats, nil
}

func takeCopy(book *models.Book) error {
	if book.AvailableCopies <= 0 {
		return apperr.Conflict("BOOK_NOT_AVAILABLE", "Нет доступных экземпляров книги")
	}
	book.AvailableCopies--
	return nil
}

func returnCopy(book *models.Book) {
	if book.AvailableCopies < book.TotalCopies {
		book.AvailableCopies++
	}
}

func markReturned(loan *models.Loan, at time.Time) {
	loan.IsReturned = true
	loan.ReturnedAt = &at
}

func availabilityPercent(available, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(int(float64(available)/float64(total)*1000+0.5)) / 10
}

func loanNotFound() error {
	return apperr.NotFound("LOAN_NOT_FOUND", "Выдача не найдена")
}
