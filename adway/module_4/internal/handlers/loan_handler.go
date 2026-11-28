package handlers

import (
	"net/http"

	"library-management-api/internal/models"
	"library-management-api/internal/response"
	"library-management-api/internal/services"
)

type LoanHandler struct {
	svc *services.LoanService
}

func NewLoanHandler(svc *services.LoanService) *LoanHandler {
	return &LoanHandler{svc: svc}
}

func (h *LoanHandler) List(w http.ResponseWriter, r *http.Request) {
	loans, err := h.svc.GetAll(r.Context())
	respond(w, http.StatusOK, loans, err)
}

func (h *LoanHandler) Active(w http.ResponseWriter, r *http.Request) {
	loans, err := h.svc.Active(r.Context())
	respond(w, http.StatusOK, loans, err)
}

func (h *LoanHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	loan, err := h.svc.GetByID(r.Context(), id)
	respond(w, http.StatusOK, loan, err)
}

func (h *LoanHandler) Borrow(w http.ResponseWriter, r *http.Request) {
	var in models.LoanInput
	if err := decodeJSON(w, r, &in); err != nil {
		response.Error(w, err)
		return
	}
	loan, err := h.svc.Borrow(r.Context(), in)
	respond(w, http.StatusCreated, loan, err)
}

func (h *LoanHandler) Return(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	loan, err := h.svc.Return(r.Context(), id)
	respond(w, http.StatusOK, loan, err)
}

func (h *LoanHandler) Statistics(w http.ResponseWriter, r *http.Request) {
	stats, err := h.svc.Statistics(r.Context())
	respond(w, http.StatusOK, stats, err)
}
