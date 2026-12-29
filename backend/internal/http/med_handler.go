package httpapi

import (
	"net/http"

	"farmacia-inventario/backend/internal/service"
)

type MedHandler struct {
	svc *service.MedicamentoService
}

func NewMedHandler(svc *service.MedicamentoService) *MedHandler {
	return &MedHandler{svc: svc}
}

func (h *MedHandler) List(w http.ResponseWriter, r *http.Request) {
	meds, err := h.svc.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, meds)
}

func (h *MedHandler) Search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	tipo := r.URL.Query().Get("tipo")
	meds, err := h.svc.Search(r.Context(), q, tipo)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, meds)
}

func (h *MedHandler) Create(w http.ResponseWriter, r *http.Request) {
	var payload service.CreateMedicamentoInput
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	created, err := h.svc.Create(r.Context(), payload)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}
