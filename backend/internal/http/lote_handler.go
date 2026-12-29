package httpapi

import (
	"net/http"

	"farmacia-inventario/backend/internal/service"
)

type LoteHandler struct {
	svc *service.LoteService
}

func NewLoteHandler(svc *service.LoteService) *LoteHandler {
	return &LoteHandler{svc: svc}
}

func (h *LoteHandler) ListByMedicamento(w http.ResponseWriter, r *http.Request) {
	medID, err := parsePathInt64(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	lotes, err := h.svc.ListByMedicamento(r.Context(), medID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lotes)
}

func (h *LoteHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	var payload service.CreateLoteInput
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	created, err := h.svc.Create(r.Context(), actor, payload)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}
