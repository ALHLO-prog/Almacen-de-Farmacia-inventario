package httpapi

import (
	"net/http"
	"strconv"

	"farmacia-inventario/backend/internal/config"
	"farmacia-inventario/backend/internal/domain"
	"farmacia-inventario/backend/internal/service"
)

type AuthHandler struct {
	cfg     config.Config
	authSvc *service.AuthService
	limiter *service.RateLimiter
}

func NewAuthHandler(cfg config.Config, authSvc *service.AuthService, limiter *service.RateLimiter) *AuthHandler {
	return &AuthHandler{
		cfg:     cfg,
		authSvc: authSvc,
		limiter: limiter,
	}
}

type requestAccountPayload struct {
	Nombre string `json:"nombre"`
	CI     int64  `json:"ci"`
}

type loginStartPayload struct {
	CI int64 `json:"ci"`
}

type loginPasswordPayload struct {
	CI       int64  `json:"ci"`
	Password string `json:"password"`
}

type approveRequestPayload struct {
	Cargo string `json:"cargo"`
}

func (h *AuthHandler) RequestAccount(w http.ResponseWriter, r *http.Request) {
	if !h.limiter.Allow("req:" + clientIP(r)) {
		writeError(w, domain.ErrRateLimited)
		return
	}
	var payload requestAccountPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	sol, err := h.authSvc.RequestAccount(r.Context(), payload.Nombre, payload.CI)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"mensaje":   "Solicitud enviada. Debes esperar a que el jefe de almacén o asistente apruebe tu usuario.",
		"solicitud": sol,
	})
}

func (h *AuthHandler) LoginStart(w http.ResponseWriter, r *http.Request) {
	if !h.limiter.Allow("login_start:" + clientIP(r)) {
		writeError(w, domain.ErrRateLimited)
		return
	}
	var payload loginStartPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	res, err := h.authSvc.LoginStart(r.Context(), payload.CI)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *AuthHandler) SetupPassword(w http.ResponseWriter, r *http.Request) {
	if !h.limiter.Allow("setup_pw:" + clientIP(r)) {
		writeError(w, domain.ErrRateLimited)
		return
	}
	var payload loginPasswordPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	res, err := h.authSvc.SetupPassword(r.Context(), payload.CI, payload.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	setSessionCookie(w, h.cfg, res.Token, res.ExpiresAt)
	writeJSON(w, http.StatusOK, map[string]any{
		"usuario": res.Usuario,
	})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if !h.limiter.Allow("login:" + clientIP(r)) {
		writeError(w, domain.ErrRateLimited)
		return
	}
	var payload loginPasswordPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	res, err := h.authSvc.Login(r.Context(), payload.CI, payload.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	setSessionCookie(w, h.cfg, res.Token, res.ExpiresAt)
	writeJSON(w, http.StatusOK, map[string]any{
		"usuario": res.Usuario,
	})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(h.cfg.CookieName); err == nil {
		_ = h.authSvc.Logout(r.Context(), cookie.Value)
	}
	clearSessionCookie(w, h.cfg)
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	u, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"usuario": u,
	})
}

func (h *AuthHandler) ListRequests(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	list, err := h.authSvc.ListRequests(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *AuthHandler) ApproveRequest(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	ci, err := parsePathInt64(r, "ci")
	if err != nil {
		writeError(w, err)
		return
	}
	var payload approveRequestPayload
	if err := decodeJSON(w, r, &payload); err != nil {
		writeError(w, err)
		return
	}
	created, err := h.authSvc.ApproveRequest(r.Context(), actor, ci, payload.Cargo)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"mensaje": "Usuario aprobado. Deberá crear su contraseña en el primer inicio de sesión.",
		"usuario": created,
	})
}

func (h *AuthHandler) RejectRequest(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	ci, err := parsePathInt64(r, "ci")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.authSvc.RejectRequest(r.Context(), actor, ci); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parsePathInt64(r *http.Request, name string) (int64, error) {
	raw := r.PathValue(name)
	val, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || val <= 0 {
		return 0, domain.NewAppError(domain.ErrInvalidInput, "INVALID_PARAM", "Parámetro numérico no válido: "+name)
	}
	return val, nil
}
