package repository

import (
	"context"
	"fmt"
	"strings"

	"library-management-api/internal/models"
)

const bookColumns = "id, title, author, year, genre, total_copies, available_copies"

type BookRepository struct{}

func scanBook(s scanner) (models.Book, error) {
	var b models.Book
	err := s.Scan(&b.ID, &b.Title, &b.Author, &b.Year, &b.Genre, &b.TotalCopies, &b.AvailableCopies)
	return b, err
}

func (BookRepository) List(ctx context.Context, q DBTX, f models.BookFilter) ([]models.Book, error) {
	where, args := BuildBookFilter(f)
	rows, err := q.QueryContext(ctx, "SELECT "+bookColumns+" FROM books"+where+" ORDER BY id", args...)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	books := make([]models.Book, 0)
	for rows.Next() {
		b, err := scanBook(rows)
		if err != nil {
			return nil, err
		}
		books = append(books, b)
	}
	return books, rows.Err()
}

func (BookRepository) Get(ctx context.Context, q DBTX, id int) (models.Book, error) {
	b, err := scanBook(q.QueryRowContext(ctx, "SELECT "+bookColumns+" FROM books WHERE id = $1", id))
	return b, translate(err)
}

func (BookRepository) GetForUpdate(ctx context.Context, q DBTX, id int) (models.Book, error) {
	b, err := scanBook(q.QueryRowContext(ctx, "SELECT "+bookColumns+" FROM books WHERE id = $1 FOR UPDATE", id))
	return b, translate(err)
}

func (BookRepository) Create(ctx context.Context, q DBTX, b *models.Book) error {
	err := q.QueryRowContext(ctx,
		`INSERT INTO books (title, author, year, genre, total_copies, available_copies)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		b.Title, b.Author, b.Year, b.Genre, b.TotalCopies, b.AvailableCopies).Scan(&b.ID)
	return translate(err)
}

func (BookRepository) Update(ctx context.Context, q DBTX, b *models.Book) error {
	return expectOneRow(q.ExecContext(ctx,
		`UPDATE books SET title = $1, author = $2, year = $3, genre = $4, total_copies = $5, available_copies = $6
		 WHERE id = $7`,
		b.Title, b.Author, b.Year, b.Genre, b.TotalCopies, b.AvailableCopies, b.ID))
}

func (BookRepository) SetAvailable(ctx context.Context, q DBTX, id, available int) error {
	return expectOneRow(q.ExecContext(ctx, "UPDATE books SET available_copies = $1 WHERE id = $2", available, id))
}

func (BookRepository) Delete(ctx context.Context, q DBTX, id int) error {
	return expectOneRow(q.ExecContext(ctx, "DELETE FROM books WHERE id = $1", id))
}

func (BookRepository) Totals(ctx context.Context, q DBTX) (books, copies, available int, err error) {
	err = q.QueryRowContext(ctx,
		"SELECT count(*), COALESCE(sum(total_copies), 0), COALESCE(sum(available_copies), 0) FROM books").
		Scan(&books, &copies, &available)
	return books, copies, available, translate(err)
}

func BuildBookFilter(f models.BookFilter) (string, []any) {
	var conds []string
	var args []any
	add := func(cond string, value any) {
		args = append(args, value)
		conds = append(conds, fmt.Sprintf(cond, len(args)))
	}
	if f.Title != "" {
		add(`title ILIKE $%d ESCAPE '\'`, LikePattern(f.Title))
	}
	if f.Author != "" {
		add(`author ILIKE $%d ESCAPE '\'`, LikePattern(f.Author))
	}
	if f.Genre != "" {
		add("lower(genre) = lower($%d)", f.Genre)
	}
	if f.Year != 0 {
		add("year = $%d", f.Year)
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func LikePattern(s string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s) + "%"
}
