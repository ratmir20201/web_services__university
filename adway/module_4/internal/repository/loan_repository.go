package repository

import (
	"context"
	"time"

	"library-management-api/internal/models"
)

const loanColumns = "id, book_id, reader_id, borrowed_at, due_date, returned_at, is_returned"

type LoanRepository struct{}

type LoanFilter struct {
	ReaderID   int
	ActiveOnly bool
}

func scanLoan(s scanner) (models.Loan, error) {
	var l models.Loan
	err := s.Scan(&l.ID, &l.BookID, &l.ReaderID, &l.BorrowedAt, &l.DueDate, &l.ReturnedAt, &l.IsReturned)
	return l, err
}

func (LoanRepository) List(ctx context.Context, q DBTX, f LoanFilter) ([]models.Loan, error) {
	query := "SELECT " + loanColumns + " FROM loans WHERE ($1 = 0 OR reader_id = $1) AND (NOT $2 OR NOT is_returned) ORDER BY id"
	rows, err := q.QueryContext(ctx, query, f.ReaderID, f.ActiveOnly)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	loans := make([]models.Loan, 0)
	for rows.Next() {
		l, err := scanLoan(rows)
		if err != nil {
			return nil, err
		}
		loans = append(loans, l)
	}
	return loans, rows.Err()
}

func (LoanRepository) Get(ctx context.Context, q DBTX, id int) (models.Loan, error) {
	l, err := scanLoan(q.QueryRowContext(ctx, "SELECT "+loanColumns+" FROM loans WHERE id = $1", id))
	return l, translate(err)
}

func (LoanRepository) GetForUpdate(ctx context.Context, q DBTX, id int) (models.Loan, error) {
	l, err := scanLoan(q.QueryRowContext(ctx, "SELECT "+loanColumns+" FROM loans WHERE id = $1 FOR UPDATE", id))
	return l, translate(err)
}

func (LoanRepository) Create(ctx context.Context, q DBTX, l *models.Loan) error {
	err := q.QueryRowContext(ctx,
		`INSERT INTO loans (book_id, reader_id, borrowed_at, due_date) VALUES ($1, $2, $3, $4) RETURNING id`,
		l.BookID, l.ReaderID, l.BorrowedAt, l.DueDate).Scan(&l.ID)
	return translate(err)
}

func (LoanRepository) MarkReturned(ctx context.Context, q DBTX, l *models.Loan) error {
	return expectOneRow(q.ExecContext(ctx,
		"UPDATE loans SET is_returned = TRUE, returned_at = $1 WHERE id = $2 AND NOT is_returned",
		l.ReturnedAt, l.ID))
}

func (LoanRepository) CountActiveByReader(ctx context.Context, q DBTX, readerID int) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, "SELECT count(*) FROM loans WHERE reader_id = $1 AND NOT is_returned", readerID).Scan(&n)
	return n, translate(err)
}

func (LoanRepository) HasActiveByBook(ctx context.Context, q DBTX, bookID int) (bool, error) {
	var exists bool
	err := q.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM loans WHERE book_id = $1 AND NOT is_returned)", bookID).Scan(&exists)
	return exists, translate(err)
}

func (LoanRepository) CountActiveAndOverdue(ctx context.Context, q DBTX, now time.Time) (active, overdue int, err error) {
	err = q.QueryRowContext(ctx,
		`SELECT count(*) FILTER (WHERE NOT is_returned),
		        count(*) FILTER (WHERE NOT is_returned AND due_date < $1)
		 FROM loans`, now).Scan(&active, &overdue)
	return active, overdue, translate(err)
}

func (LoanRepository) TopBooks(ctx context.Context, q DBTX, limit int) ([]models.TopBook, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT l.book_id, b.title, count(*) AS loans
		 FROM loans l JOIN books b ON b.id = l.book_id
		 GROUP BY l.book_id, b.title
		 ORDER BY loans DESC, l.book_id
		 LIMIT $1`, limit)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	top := make([]models.TopBook, 0, limit)
	for rows.Next() {
		var t models.TopBook
		if err := rows.Scan(&t.BookID, &t.Title, &t.Loans); err != nil {
			return nil, err
		}
		top = append(top, t)
	}
	return top, rows.Err()
}

func (LoanRepository) CountByMonth(ctx context.Context, q DBTX, year int) ([12]int, error) {
	var months [12]int
	rows, err := q.QueryContext(ctx,
		`SELECT extract(month FROM borrowed_at)::int, count(*)
		 FROM loans WHERE extract(year FROM borrowed_at)::int = $1
		 GROUP BY 1`, year)
	if err != nil {
		return months, translate(err)
	}
	defer rows.Close()
	for rows.Next() {
		var month, count int
		if err := rows.Scan(&month, &count); err != nil {
			return months, err
		}
		if month >= 1 && month <= 12 {
			months[month-1] = count
		}
	}
	return months, rows.Err()
}
