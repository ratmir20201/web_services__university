package handlers

import (
	"net/http"

	"library-management-api/internal/models"
	"library-management-api/internal/response"
	"library-management-api/internal/services"
)

type ReaderHandler struct {
	svc *services.ReaderService
}

func NewReaderHandler(svc *services.ReaderService) *ReaderHandler {
	return &ReaderHandler{svc: svc}
}

func (h *ReaderHandler) List(w http.ResponseWriter, r *http.Request) {
	readers, err := h.svc.GetAll(r.Context(), r.URL.Query().Get("name"))
	respond(w, http.StatusOK, readers, err)
}

func (h *ReaderHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	reader, err := h.svc.GetByID(r.Context(), id)
	respond(w, http.StatusOK, reader, err)
}

func (h *ReaderHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in models.ReaderInput
	if err := decodeJSON(w, r, &in); err != nil {
		response.Error(w, err)
		return
	}
	reader, err := h.svc.Create(r.Context(), in)
	respond(w, http.StatusCreated, reader, err)
}

func (h *ReaderHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in models.ReaderInput
	if err := decodeJSON(w, r, &in); err != nil {
		response.Error(w, err)
		return
	}
	reader, err := h.svc.Update(r.Context(), id, in)
	respond(w, http.StatusOK, reader, err)
}

func (h *ReaderHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	err = h.svc.Delete(r.Context(), id)
	respond(w, http.StatusOK, map[string]int{"deletedId": id}, err)
}

func (h *ReaderHandler) Loans(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	loans, err := h.svc.Loans(r.Context(), id)
	respond(w, http.StatusOK, loans, err)
}
