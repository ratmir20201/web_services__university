package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"library-management-api/internal/apperr"
	"library-management-api/internal/response"
)

const maxBodyBytes = 1 << 20

func pathID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, apperr.BadRequest("INVALID_ID", "id должен быть положительным целым числом")
	}
	return id, nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
		return apperr.BadRequest("INVALID_CONTENT_TYPE", "Ожидается Content-Type: application/json")
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		return apperr.BadRequest("BODY_TOO_LARGE", "Тело запроса больше 1 МБ или не прочитано")
	}
	if !utf8.Valid(body) {
		return apperr.BadRequest("INVALID_ENCODING", "Тело запроса должно быть в кодировке UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return apperr.BadRequest("EMPTY_BODY", "Тело запроса пустое")
		}
		return apperr.BadRequest("INVALID_JSON", "Некорректный JSON: "+err.Error())
	}
	if dec.More() {
		return apperr.BadRequest("INVALID_JSON", "В теле запроса должен быть один JSON-объект")
	}
	return nil
}

func respond(w http.ResponseWriter, status int, result any, err error) {
	if err != nil {
		response.Error(w, err)
		return
	}
	response.JSON(w, status, result)
}

func NotFound(w http.ResponseWriter, r *http.Request) {
	response.Fail(w, http.StatusNotFound, "ROUTE_NOT_FOUND", "Маршрут "+r.URL.Path+" не найден")
}

func MethodNotAllowed(allowed string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allowed)
		response.Fail(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED",
			"Метод "+r.Method+" не поддерживается, допустимо: "+allowed)
	}
}
