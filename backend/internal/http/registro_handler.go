package httpapi

import (
	"net/http"
	"strconv"

	"farmacia-inventario/backend/internal/service"
)

type RegistroHandler struct {
	svc *service.RegistroService
}

func NewRegistroHandler(svc *service.RegistroService) *RegistroHandler {
	return &RegistroHandler{svc: svc}
}

type updateNotaPayload struct {
	Nota string `json:"nota"`
}

func (h *RegistroHandler) List(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	regs, err := h.svc.List(r.Context(), limit, offset)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, regs)
}

func (h *RegistroHandler) CreateDirectMovement(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	var payload service.DirectMovementInput
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	result, err := h.svc.CreateDirectMovement(r.Context(), actor, payload)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (h *RegistroHandler) UpdateNota(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	id, err := parsePathInt64(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var payload updateNotaPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	updated, err := h.svc.UpdateNota(r.Context(), actor, id, payload.Nota)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
