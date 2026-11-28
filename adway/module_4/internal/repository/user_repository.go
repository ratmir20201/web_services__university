package repository

import (
	"context"

	"library-management-api/internal/models"
)

const userColumns = "id, username, email, password_hash, role, created_at"

type UserRepository struct{}

func scanUser(s scanner) (models.User, error) {
	var u models.User
	err := s.Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt)
	return u, err
}

func (UserRepository) Create(ctx context.Context, q DBTX, u *models.User) error {
	err := q.QueryRowContext(ctx,
		`INSERT INTO users (username, email, password_hash, role) VALUES ($1, $2, $3, $4)
		 RETURNING id, created_at`,
		u.Username, u.Email, u.PasswordHash, u.Role).Scan(&u.ID, &u.CreatedAt)
	return translate(err)
}

func (UserRepository) GetByID(ctx context.Context, q DBTX, id int) (models.User, error) {
	u, err := scanUser(q.QueryRowContext(ctx, "SELECT "+userColumns+" FROM users WHERE id = $1", id))
	return u, translate(err)
}

func (UserRepository) GetByLogin(ctx context.Context, q DBTX, login string) (models.User, error) {
	u, err := scanUser(q.QueryRowContext(ctx,
		"SELECT "+userColumns+" FROM users WHERE lower(email) = lower($1) OR username = $1", login))
	return u, translate(err)
}
