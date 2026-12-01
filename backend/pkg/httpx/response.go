// Package httpx holds the HTTP plumbing shared by services: JSON responses, errors,
// middleware, graceful server and the internal service-to-service client.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

// APIError is an error that maps directly to an HTTP response.
type APIError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string { return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message) }

func NewError(status int, code, message string) *APIError {
	return &APIError{Status: status, Code: code, Message: message}
}

func BadRequest(message string) *APIError {
	return NewError(http.StatusBadRequest, "bad_request", message)
}

func NotFound(message string) *APIError {
	return NewError(http.StatusNotFound, "not_found", message)
}

type errorEnvelope struct {
	Error *APIError `json:"error"`
}

// JSON writes v with the given status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// Error writes an APIError, or a generic 500 for anything else (logging the cause).
func Error(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		JSON(w, apiErr.Status, errorEnvelope{Error: apiErr})
		return
	}
	log.ErrorContext(r.Context(), "request failed", "err", err, "path", r.URL.Path, "request_id", RequestID(r.Context()))
	JSON(w, http.StatusInternalServerError, errorEnvelope{Error: &APIError{
		Code:    "internal",
		Message: "Что-то пошло не так. Попробуйте ещё раз.",
	}})
}

// WriteError writes an explicit error without logging.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, errorEnvelope{Error: &APIError{Code: code, Message: message}})
}

const maxBodyBytes = 1 << 20

// Decode reads a JSON body into dst, capping its size and rejecting trailing garbage.
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return BadRequest("Пустое тело запроса")
		}
		return BadRequest("Некорректный JSON: " + err.Error())
	}
	if dec.More() {
		return BadRequest("Лишние данные после JSON")
	}
	return nil
}
