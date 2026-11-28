package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"library-management-api/internal/database"
)

const minSecretLength = 32

type Config struct {
	HTTPAddr  string
	DB        database.Config
	JWTSecret string
	JWTTTL    time.Duration
}

func Load() (Config, error) {
	if err := LoadDotEnv(".env"); err != nil {
		return Config{}, err
	}
	cfg := Config{
		HTTPAddr:  ":" + getenv("HTTP_PORT", "8080"),
		DB:        database.ConfigFromEnv(),
		JWTSecret: os.Getenv("JWT_SECRET"),
		JWTTTL:    60 * time.Minute,
	}
	if v := os.Getenv("JWT_TTL_MINUTES"); v != "" {
		minutes, err := strconv.Atoi(v)
		if err != nil || minutes <= 0 {
			return Config{}, errors.New("JWT_TTL_MINUTES должен быть положительным числом")
		}
		cfg.JWTTTL = time.Duration(minutes) * time.Minute
	}
	if len(cfg.JWTSecret) < minSecretLength {
		return Config{}, fmt.Errorf("JWT_SECRET не задан или короче %d символов", minSecretLength)
	}
	if cfg.DB.Password == "" {
		return Config{}, errors.New("DB_PASSWORD не задан (см. .env.example)")
	}
	return cfg, nil
}

func LoadDotEnv(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("чтение %s: %w", path, err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, value)
		}
	}
	return sc.Err()
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
