package handlers

import (
	"net/http"
	"time"

	"library-management-api/internal/apperr"
	"library-management-api/internal/middleware"
	"library-management-api/internal/models"
	"library-management-api/internal/response"
	"library-management-api/internal/services"
)

type AuthHandler struct {
	svc *services.AuthService
}

func NewAuthHandler(svc *services.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var in models.RegisterInput
	if err := decodeJSON(w, r, &in); err != nil {
		response.Error(w, err)
		return
	}
	user, err := h.svc.Register(r.Context(), in)
	respond(w, http.StatusCreated, user, err)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var in models.LoginInput
	if err := decodeJSON(w, r, &in); err != nil {
		response.Error(w, err)
		return
	}
	result, err := h.svc.Login(r.Context(), in)
	respond(w, http.StatusOK, result, err)
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	id, ok := middleware.IdentityFrom(r.Context())
	if !ok {
		response.Error(w, apperr.Unauthorized("MISSING_TOKEN", "Требуется авторизация"))
		return
	}
	user, err := h.svc.Me(r.Context(), id.UserID)
	respond(w, http.StatusOK, user, err)
}

type HealthHandler struct {
	svc *services.HealthService
}

func NewHealthHandler(svc *services.HealthService) *HealthHandler {
	return &HealthHandler{svc: svc}
}

func (h *HealthHandler) App(w http.ResponseWriter, r *http.Request) {
	response.JSON(w, http.StatusOK, map[string]string{"status": "ok", "time": time.Now().UTC().Format(time.RFC3339)})
}

func (h *HealthHandler) DB(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.CheckDB(r.Context()); err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, http.StatusOK, map[string]string{"database": "up"})
}
