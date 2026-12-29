package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"farmacia-inventario/backend/internal/domain"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Error("failed to encode json response", "err", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	status, code, msg := mapError(err)
	if status == http.StatusInternalServerError {
		slog.Error("internal server error", "err", err)
	}
	writeJSON(w, status, errorEnvelope{
		Error: errorBody{
			Code:    code,
			Message: msg,
		},
	})
}

func mapError(err error) (int, string, string) {
	var appErr *domain.AppError
	code := "INTERNAL_ERROR"
	msg := "Ocurrió un error interno en el servidor."
	if errors.As(err, &appErr) {
		if appErr.Code != "" {
			code = appErr.Code
		}
		if appErr.Message != "" {
			msg = appErr.Message
		}
	}

	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		if code == "INTERNAL_ERROR" {
			code = "INVALID_INPUT"
		}
		return http.StatusBadRequest, code, msg
	case errors.Is(err, domain.ErrUnauthorized):
		if code == "INTERNAL_ERROR" {
			code = "UNAUTHORIZED"
			msg = "Debes iniciar sesión para continuar."
		}
		return http.StatusUnauthorized, code, msg
	case errors.Is(err, domain.ErrForbidden), errors.Is(err, domain.ErrAccountPending), errors.Is(err, domain.ErrAccountDisabled):
		if code == "INTERNAL_ERROR" {
			code = "FORBIDDEN"
			msg = "No tienes permisos para realizar esta acción."
		}
		return http.StatusForbidden, code, msg
	case errors.Is(err, domain.ErrNotFound):
		if code == "INTERNAL_ERROR" {
			code = "NOT_FOUND"
			msg = "Recurso no encontrado."
		}
		return http.StatusNotFound, code, msg
	case errors.Is(err, domain.ErrVersionConflict):
		return http.StatusConflict, code, msg
	case errors.Is(err, domain.ErrInsufficientStock):
		return http.StatusConflict, code, msg
	case errors.Is(err, domain.ErrInvalidState):
		return http.StatusConflict, code, msg
	case errors.Is(err, domain.ErrConflict):
		if code == "INTERNAL_ERROR" {
			code = "CONFLICT"
		}
		return http.StatusConflict, code, msg
	case errors.Is(err, domain.ErrRateLimited):
		if code == "INTERNAL_ERROR" {
			code = "RATE_LIMITED"
			msg = "Demasiados intentos. Espera un momento e intenta de nuevo."
		}
		return http.StatusTooManyRequests, code, msg
	default:
		return http.StatusInternalServerError, "INTERNAL_ERROR", "Ocurrió un error interno en el servidor."
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return domain.NewAppError(domain.ErrInvalidInput, "INVALID_JSON", "El cuerpo de la solicitud no es un JSON válido.")
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return domain.NewAppError(domain.ErrInvalidInput, "INVALID_JSON", "El cuerpo JSON contiene datos inesperados.")
	}
	return nil
}
