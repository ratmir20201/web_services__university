package handlers

import (
	"net/http"
	"strconv"

	"library-management-api/internal/apperr"
	"library-management-api/internal/models"
	"library-management-api/internal/response"
	"library-management-api/internal/services"
)

type BookHandler struct {
	svc *services.BookService
}

func NewBookHandler(svc *services.BookService) *BookHandler {
	return &BookHandler{svc: svc}
}

func (h *BookHandler) List(w http.ResponseWriter, r *http.Request) {
	books, err := h.svc.GetAll(r.Context())
	respond(w, http.StatusOK, books, err)
}

func (h *BookHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	book, err := h.svc.GetByID(r.Context(), id)
	respond(w, http.StatusOK, book, err)
}

func (h *BookHandler) Search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := models.BookFilter{Title: q.Get("title"), Author: q.Get("author"), Genre: q.Get("genre")}
	if y := q.Get("year"); y != "" {
		year, err := strconv.Atoi(y)
		if err != nil {
			response.Error(w, apperr.BadRequest("INVALID_QUERY", "year должен быть числом"))
			return
		}
		filter.Year = year
	}
	books, err := h.svc.Search(r.Context(), filter)
	respond(w, http.StatusOK, books, err)
}

func (h *BookHandler) Create(w http.ResponseWriter, r *http.Request) {
	var in models.BookInput
	if err := decodeJSON(w, r, &in); err != nil {
		response.Error(w, err)
		return
	}
	book, err := h.svc.Create(r.Context(), in)
	respond(w, http.StatusCreated, book, err)
}

func (h *BookHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in models.BookInput
	if err := decodeJSON(w, r, &in); err != nil {
		response.Error(w, err)
		return
	}
	book, err := h.svc.Update(r.Context(), id, in)
	respond(w, http.StatusOK, book, err)
}

func (h *BookHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	err = h.svc.Delete(r.Context(), id)
	respond(w, http.StatusOK, map[string]int{"deletedId": id}, err)
}
