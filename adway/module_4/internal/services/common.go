package services

import (
	"context"
	"database/sql"
	"errors"

	"library-management-api/internal/apperr"
	"library-management-api/internal/database"
)

func withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, database.QueryTimeout)
}

func dbError(err error) error {
	if err == nil {
		return nil
	}
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		return err
	}
	if database.IsUnavailable(err) {
		return apperr.Unavailable("DB_UNAVAILABLE", "База данных временно недоступна")
	}
	return err
}

func inTx(ctx context.Context, db *sql.DB, opts *sql.TxOptions, fn func(tx *sql.Tx) error) (err error) {
	tx, err := db.BeginTx(ctx, opts)
	if err != nil {
		return dbError(err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return dbError(err)
	}
	if err := tx.Commit(); err != nil {
		return dbError(err)
	}
	return nil
}

type HealthService struct {
	db *sql.DB
}

func NewHealthService(db *sql.DB) *HealthService {
	return &HealthService{db: db}
}

func (s *HealthService) CheckDB(ctx context.Context) error {
	if err := database.Ping(ctx, s.db); err != nil {
		return apperr.Unavailable("DB_UNAVAILABLE", "Нет соединения с базой данных")
	}
	return nil
}
