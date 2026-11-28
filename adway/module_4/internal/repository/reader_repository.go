package repository

import (
	"context"

	"library-management-api/internal/models"
)

const readerColumns = "id, first_name, last_name, email, age, is_active"

type ReaderRepository struct{}

func scanReader(s scanner) (models.Reader, error) {
	var r models.Reader
	err := s.Scan(&r.ID, &r.FirstName, &r.LastName, &r.Email, &r.Age, &r.IsActive)
	return r, err
}

func (ReaderRepository) List(ctx context.Context, q DBTX, name string) ([]models.Reader, error) {
	query := "SELECT " + readerColumns + " FROM readers"
	var args []any
	if name != "" {
		query += ` WHERE (first_name || ' ' || last_name) ILIKE $1 ESCAPE '\'`
		args = append(args, LikePattern(name))
	}
	rows, err := q.QueryContext(ctx, query+" ORDER BY id", args...)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	readers := make([]models.Reader, 0)
	for rows.Next() {
		r, err := scanReader(rows)
		if err != nil {
			return nil, err
		}
		readers = append(readers, r)
	}
	return readers, rows.Err()
}

func (ReaderRepository) Get(ctx context.Context, q DBTX, id int) (models.Reader, error) {
	r, err := scanReader(q.QueryRowContext(ctx, "SELECT "+readerColumns+" FROM readers WHERE id = $1", id))
	return r, translate(err)
}

func (ReaderRepository) GetForUpdate(ctx context.Context, q DBTX, id int) (models.Reader, error) {
	r, err := scanReader(q.QueryRowContext(ctx, "SELECT "+readerColumns+" FROM readers WHERE id = $1 FOR UPDATE", id))
	return r, translate(err)
}

func (ReaderRepository) Create(ctx context.Context, q DBTX, r *models.Reader) error {
	err := q.QueryRowContext(ctx,
		`INSERT INTO readers (first_name, last_name, email, age, is_active)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		r.FirstName, r.LastName, r.Email, r.Age, r.IsActive).Scan(&r.ID)
	return translate(err)
}

func (ReaderRepository) Update(ctx context.Context, q DBTX, r *models.Reader) error {
	return expectOneRow(q.ExecContext(ctx,
		`UPDATE readers SET first_name = $1, last_name = $2, email = $3, age = $4, is_active = $5 WHERE id = $6`,
		r.FirstName, r.LastName, r.Email, r.Age, r.IsActive, r.ID))
}

func (ReaderRepository) Delete(ctx context.Context, q DBTX, id int) error {
	return expectOneRow(q.ExecContext(ctx, "DELETE FROM readers WHERE id = $1", id))
}

func (ReaderRepository) Count(ctx context.Context, q DBTX) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM readers").Scan(&n)
	return n, translate(err)
}
