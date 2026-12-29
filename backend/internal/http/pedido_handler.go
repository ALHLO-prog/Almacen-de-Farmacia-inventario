package httpapi

import (
	"net/http"

	"farmacia-inventario/backend/internal/service"
)

type PedidoHandler struct {
	svc *service.PedidoService
}

func NewPedidoHandler(svc *service.PedidoService) *PedidoHandler {
	return &PedidoHandler{svc: svc}
}

type acceptPedidosPayload struct {
	Movimientos []service.AcceptPedidoItem `json:"movimientos"`
}

type rejectPedidoPayload struct {
	ExpectedVersion int `json:"expected_version"`
}

func (h *PedidoHandler) List(w http.ResponseWriter, r *http.Request) {
	dia := r.URL.Query().Get("dia")
	estado := r.URL.Query().Get("estado")
	pedidos, err := h.svc.List(r.Context(), dia, estado)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pedidos)
}

func (h *PedidoHandler) CreateBulk(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	var payload service.CreatePedidoBulkInput
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	created, err := h.svc.CreateBulk(r.Context(), actor, payload)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *PedidoHandler) UpdateCantidad(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathInt64(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var payload service.UpdatePedidoInput
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	updated, err := h.svc.UpdateCantidad(r.Context(), id, payload)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *PedidoHandler) AcceptBulk(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	var payload acceptPedidosPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	if err := h.svc.AcceptBulk(r.Context(), actor, payload.Movimientos); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"mensaje": "Pedido procesado y stock actualizado correctamente.",
	})
}

func (h *PedidoHandler) Reject(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	id, err := parsePathInt64(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	var payload rejectPedidoPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	updated, err := h.svc.Reject(r.Context(), actor, id, payload.ExpectedVersion)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
