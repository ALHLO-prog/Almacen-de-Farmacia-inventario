package httpapi

import (
	"net/http"

	"farmacia-inventario/backend/internal/service"
)

type UsuarioHandler struct {
	svc *service.UsuarioService
}

func NewUsuarioHandler(svc *service.UsuarioService) *UsuarioHandler {
	return &UsuarioHandler{svc: svc}
}

func (h *UsuarioHandler) List(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	users, err := h.svc.List(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (h *UsuarioHandler) GetByCI(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	ci, err := parsePathInt64(r, "ci")
	if err != nil {
		writeError(w, err)
		return
	}
	user, err := h.svc.GetByCI(r.Context(), actor, ci)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *UsuarioHandler) Update(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	ci, err := parsePathInt64(r, "ci")
	if err != nil {
		writeError(w, err)
		return
	}
	var payload service.UpdateUsuarioInput
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	updated, err := h.svc.Update(r.Context(), actor, ci, payload)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *UsuarioHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	ci, err := parsePathInt64(r, "ci")
	if err != nil {
		writeError(w, err)
		return
	}
	target, err := h.svc.ResetPassword(r.Context(), actor, ci)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mensaje": "Contraseña reseteada. El usuario deberá crear una nueva en su próximo inicio de sesión.",
		"usuario": target,
	})
}
