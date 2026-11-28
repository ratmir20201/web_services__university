package services

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"library-management-api/internal/apperr"
	"library-management-api/internal/models"
	"library-management-api/internal/repository"
)

type ReaderService struct {
	db      *sql.DB
	readers repository.ReaderRepository
	loans   repository.LoanRepository
}

func NewReaderService(db *sql.DB) *ReaderService {
	return &ReaderService{db: db}
}

func (s *ReaderService) GetAll(ctx context.Context, name string) ([]models.Reader, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	readers, err := s.readers.List(ctx, s.db, strings.TrimSpace(name))
	return readers, dbError(err)
}

func (s *ReaderService) GetByID(ctx context.Context, id int) (*models.Reader, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	reader, err := s.readers.Get(ctx, s.db, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, readerNotFound()
	}
	if err != nil {
		return nil, dbError(err)
	}
	return &reader, nil
}

func (s *ReaderService) Create(ctx context.Context, in models.ReaderInput) (*models.Reader, error) {
	if err := validateReader(in); err != nil {
		return nil, err
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	reader := models.Reader{IsActive: true}
	applyReaderInput(&reader, in)
	if err := s.readers.Create(ctx, s.db, &reader); err != nil {
		return nil, readerWriteError(err)
	}
	return &reader, nil
}

func (s *ReaderService) Update(ctx context.Context, id int, in models.ReaderInput) (*models.Reader, error) {
	if err := validateReader(in); err != nil {
		return nil, err
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	var reader models.Reader
	err := inTx(ctx, s.db, nil, func(tx *sql.Tx) error {
		var err error
		reader, err = s.readers.GetForUpdate(ctx, tx, id)
		if errors.Is(err, repository.ErrNotFound) {
			return readerNotFound()
		}
		if err != nil {
			return err
		}
		applyReaderInput(&reader, in)
		return readerWriteError(s.readers.Update(ctx, tx, &reader))
	})
	if err != nil {
		return nil, err
	}
	return &reader, nil
}

func (s *ReaderService) Delete(ctx context.Context, id int) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	return inTx(ctx, s.db, nil, func(tx *sql.Tx) error {
		if _, err := s.readers.GetForUpdate(ctx, tx, id); errors.Is(err, repository.ErrNotFound) {
			return readerNotFound()
		} else if err != nil {
			return err
		}
		active, err := s.loans.CountActiveByReader(ctx, tx, id)
		if err != nil {
			return err
		}
		if active > 0 {
			return apperr.Conflict("READER_HAS_ACTIVE_LOANS", "У читателя есть активные выдачи")
		}
		return s.readers.Delete(ctx, tx, id)
	})
}

func (s *ReaderService) Loans(ctx context.Context, id int) ([]models.Loan, error) {
	if _, err := s.GetByID(ctx, id); err != nil {
		return nil, err
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	loans, err := s.loans.List(ctx, s.db, repository.LoanFilter{ReaderID: id})
	return loans, dbError(err)
}

func validateReader(in models.ReaderInput) error {
	switch {
	case strings.TrimSpace(in.FirstName) == "":
		return apperr.BadRequest("VALIDATION_ERROR", "Поле firstName обязательно")
	case strings.TrimSpace(in.LastName) == "":
		return apperr.BadRequest("VALIDATION_ERROR", "Поле lastName обязательно")
	case !isValidEmail(in.Email):
		return apperr.BadRequest("VALIDATION_ERROR", "Некорректный email")
	case in.Age < 6 || in.Age > 120:
		return apperr.BadRequest("VALIDATION_ERROR", "Возраст должен быть от 6 до 120")
	}
	return nil
}

func isValidEmail(email string) bool {
	email = strings.TrimSpace(email)
	at := strings.Index(email, "@")
	return at > 0 && strings.Contains(email[at:], ".") && !strings.ContainsAny(email, " ,") && len(email) <= 254
}

func applyReaderInput(reader *models.Reader, in models.ReaderInput) {
	reader.FirstName = strings.TrimSpace(in.FirstName)
	reader.LastName = strings.TrimSpace(in.LastName)
	reader.Email = strings.ToLower(strings.TrimSpace(in.Email))
	reader.Age = in.Age
	if in.IsActive != nil {
		reader.IsActive = *in.IsActive
	}
}

func readerWriteError(err error) error {
	if errors.Is(err, repository.ErrDuplicate) {
		return apperr.Conflict("EMAIL_ALREADY_EXISTS", "Читатель с таким email уже зарегистрирован")
	}
	return dbError(err)
}

func readerNotFound() error {
	return apperr.NotFound("READER_NOT_FOUND", "Читатель не найден")
}
