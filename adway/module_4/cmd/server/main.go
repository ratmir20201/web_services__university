package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"library-management-api/internal/auth"
	"library-management-api/internal/config"
	"library-management-api/internal/database"
	"library-management-api/internal/router"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("конфигурация: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg.DB)
	if err != nil {
		log.Fatalf("%v", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		log.Fatalf("%v", err)
	}
	log.Printf("PostgreSQL подключён: %s:%s/%s", cfg.DB.Host, cfg.DB.Port, cfg.DB.Name)

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router.New(db, auth.NewTokenManager(cfg.JWTSecret, cfg.JWTTTL)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("Library Management API запущен на http://localhost%s", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP-сервер: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("остановка сервера...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("остановка: %v", err)
	}
}
