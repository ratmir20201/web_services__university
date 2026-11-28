package services

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"library-management-api/internal/apperr"
	"library-management-api/internal/auth"
	"library-management-api/internal/models"
	"library-management-api/internal/repository"
)

const (
	MinPasswordLength = 8
	MaxPasswordLength = 72
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,32}$`)

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("timing-equalizer"), bcrypt.DefaultCost)

type AuthService struct {
	db     *sql.DB
	users  repository.UserRepository
	tokens *auth.TokenManager
}

func NewAuthService(db *sql.DB, tokens *auth.TokenManager) *AuthService {
	return &AuthService{db: db, tokens: tokens}
}

func (s *AuthService) Register(ctx context.Context, in models.RegisterInput) (*models.User, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if err := validateRegistration(in); err != nil {
		return nil, err
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	user := models.User{Username: in.Username, Email: in.Email, PasswordHash: hash, Role: models.RoleUser}
	if err := s.users.Create(ctx, s.db, &user); err != nil {
		var dup *repository.DuplicateError
		if errors.As(err, &dup) {
			if dup.Constraint == "users_username_key" {
				return nil, apperr.Conflict("USERNAME_ALREADY_EXISTS", "Имя пользователя уже занято")
			}
			return nil, apperr.Conflict("EMAIL_ALREADY_EXISTS", "Пользователь с таким email уже зарегистрирован")
		}
		return nil, dbError(err)
	}
	return &user, nil
}

func (s *AuthService) Login(ctx context.Context, in models.LoginInput) (*models.AuthResult, error) {
	login := strings.TrimSpace(in.Email)
	if login == "" {
		login = strings.TrimSpace(in.Username)
	}
	if login == "" || in.Password == "" {
		return nil, apperr.BadRequest("VALIDATION_ERROR", "Укажите email (или username) и password")
	}
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	user, err := s.users.GetByLogin(ctx, s.db, login)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, dbError(err)
	}
	if errors.Is(err, repository.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(in.Password))
		return nil, invalidCredentials()
	}
	if !CheckPassword(user.PasswordHash, in.Password) {
		return nil, invalidCredentials()
	}
	token, expires, err := s.tokens.Generate(user.ID, user.Username, user.Role)
	if err != nil {
		return nil, err
	}
	return &models.AuthResult{AccessToken: token, TokenType: "Bearer", ExpiresAt: expires, User: user}, nil
}

func (s *AuthService) Me(ctx context.Context, userID int) (*models.User, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	user, err := s.users.GetByID(ctx, s.db, userID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperr.Unauthorized("USER_NOT_FOUND", "Пользователь из токена не найден")
	}
	if err != nil {
		return nil, dbError(err)
	}
	return &user, nil
}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func validateRegistration(in models.RegisterInput) error {
	switch {
	case !usernamePattern.MatchString(in.Username):
		return apperr.BadRequest("VALIDATION_ERROR", "username: 3-32 символа, латиница, цифры, _ . -")
	case !isValidEmail(in.Email):
		return apperr.BadRequest("VALIDATION_ERROR", "Некорректный email")
	case len(in.Password) < MinPasswordLength:
		return apperr.BadRequest("VALIDATION_ERROR", "Пароль должен быть не короче 8 символов")
	case len(in.Password) > MaxPasswordLength:
		return apperr.BadRequest("VALIDATION_ERROR", "Пароль должен быть не длиннее 72 байт")
	}
	return nil
}

func invalidCredentials() error {
	return apperr.Unauthorized("INVALID_CREDENTIALS", "Неверный логин или пароль")
}
