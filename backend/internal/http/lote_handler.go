package httpapi

import (
	"net/http"
	"strconv"
	"strings"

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

func (h *LoteHandler) ListVencimientos(w http.ResponseWriter, r *http.Request) {
	days := 30
	if raw := strings.TrimSpace(r.URL.Query().Get("days")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			days = parsed
		}
	}
	resp, err := h.svc.ListVencimientos(r.Context(), days)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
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

func (h *LoteHandler) UpdateCodigoBarras(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	loteID, err := parsePathInt64(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var payload struct {
		CodigoBarras *string `json:"codigo_barras"`
	}
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	updated, err := h.svc.UpdateCodigoBarras(r.Context(), actor, loteID, payload.CodigoBarras)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *LoteHandler) LookupByCode(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	res, err := h.svc.LookupByCode(r.Context(), code)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *LoteHandler) ListRegistrosByLote(w http.ResponseWriter, r *http.Request) {
	loteID, err := parsePathInt64(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	regs, err := h.svc.ListRegistrosByLote(r.Context(), loteID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, regs)
}
