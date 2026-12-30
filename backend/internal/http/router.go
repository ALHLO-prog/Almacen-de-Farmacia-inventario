package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"farmacia-inventario/backend/internal/config"
	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
	"farmacia-inventario/backend/internal/events"
	"farmacia-inventario/backend/internal/service"
)

const apiWriteTimeout = 10 * time.Second

type Dependencies struct {
	Cfg       config.Config
	DB        *db.DB
	Hub       *events.Hub
	AuthSvc   *service.AuthService
	UserSvc   *service.UsuarioService
	MedSvc    *service.MedicamentoService
	LoteSvc   *service.LoteService
	PedSvc    *service.PedidoService
	RegSvc    *service.RegistroService
	ExportSvc *service.ExportService
	AuditSvc  *service.AuditService
	Limiter   *service.RateLimiter
}

// NewRouter builds the complete stdlib net/http mux serving /api/*, SSE /api/events, and SPA static files.
func NewRouter(deps Dependencies) http.Handler {
	mux := http.NewServeMux()

	healthH := NewHealthHandler(deps.DB)
	authH := NewAuthHandler(deps.Cfg, deps.AuthSvc, deps.Limiter)
	userH := NewUsuarioHandler(deps.UserSvc)
	medH := NewMedHandler(deps.MedSvc)
	loteH := NewLoteHandler(deps.LoteSvc)
	pedH := NewPedidoHandler(deps.PedSvc)
	regH := NewRegistroHandler(deps.RegSvc)
	exportH := NewExportHandler(deps.ExportSvc)
	auditH := NewAuditHandler(deps.AuditSvc)
	sseH := NewSSEHandler(deps.Hub)

	managers := []string{domain.RoleJefeAlmacen, domain.RoleAsistente}
	jefeOnly := []string{domain.RoleJefeAlmacen}

	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return requireAuth(deps.Cfg, deps.AuthSvc, jsonWriteDeadline(apiWriteTimeout, h))
	}
	authedRoles := func(roles []string, h http.HandlerFunc) http.HandlerFunc {
		return requireAuth(deps.Cfg, deps.AuthSvc, requireRoles(roles, jsonWriteDeadline(apiWriteTimeout, h)))
	}
	pub := func(h http.HandlerFunc) http.HandlerFunc {
		return jsonWriteDeadline(apiWriteTimeout, h)
	}

	// Health
	mux.HandleFunc("GET /api/health", pub(healthH.Check))

	// Public auth & 2-step CI login
	mux.HandleFunc("POST /api/auth/request", pub(authH.RequestAccount))
	mux.HandleFunc("POST /api/auth/login/start", pub(authH.LoginStart))
	mux.HandleFunc("POST /api/auth/login/setup-password", pub(authH.SetupPassword))
	mux.HandleFunc("POST /api/auth/login", pub(authH.Login))

	// Authenticated auth & requests management
	mux.HandleFunc("POST /api/auth/logout", authed(authH.Logout))
	mux.HandleFunc("GET /api/auth/me", authed(authH.Me))
	mux.HandleFunc("GET /api/auth/requests", authedRoles(managers, authH.ListRequests))
	mux.HandleFunc("POST /api/auth/requests/{ci}/approve", authedRoles(managers, authH.ApproveRequest))
	mux.HandleFunc("DELETE /api/auth/requests/{ci}", authedRoles(managers, authH.RejectRequest))

	// Usuarios
	mux.HandleFunc("GET /api/usuarios", authedRoles(managers, userH.List))
	mux.HandleFunc("GET /api/usuarios/{ci}", authed(userH.GetByCI))
	mux.HandleFunc("PATCH /api/usuarios/{ci}", authedRoles(jefeOnly, userH.Update))
	mux.HandleFunc("POST /api/usuarios/{ci}/reset-password", authedRoles(jefeOnly, userH.ResetPassword))

	// Medicamentos
	mux.HandleFunc("GET /api/meds", authed(medH.List))
	mux.HandleFunc("GET /api/meds/search", authed(medH.Search))
	mux.HandleFunc("POST /api/meds", authed(medH.Create))

	// Lotes
	mux.HandleFunc("GET /api/lotes/vencimientos", authed(loteH.ListVencimientos))
	mux.HandleFunc("GET /api/lotes/lookup", authed(loteH.LookupByCode))
	mux.HandleFunc("GET /api/lotes/{id}/registros", authed(loteH.ListRegistrosByLote))
	mux.HandleFunc("PATCH /api/lotes/{id}/codigo-barras", authed(loteH.UpdateCodigoBarras))
	mux.HandleFunc("GET /api/meds/{id}/lotes", authed(loteH.ListByMedicamento))
	mux.HandleFunc("POST /api/lotes", authed(loteH.Create))

	// Inventario export (solo jefe_almacen y asistente) y respaldo DB (solo jefe_almacen)
	mux.HandleFunc("GET /api/inventario/export", authedRoles(managers, exportH.ExportInventory))
	mux.HandleFunc("GET /api/backup/db", authedRoles(jefeOnly, exportH.ExportDatabaseBackup))

	// Pedidos
	mux.HandleFunc("GET /api/pedidos", authed(pedH.List))
	mux.HandleFunc("POST /api/pedidos", authed(pedH.CreateBulk))
	mux.HandleFunc("PATCH /api/pedidos/{id}", authed(pedH.UpdateCantidad))
	mux.HandleFunc("POST /api/pedidos/aceptar", authed(pedH.AcceptBulk))
	mux.HandleFunc("POST /api/pedidos/{id}/rechazar", authedRoles(managers, pedH.Reject))

	// Registros
	mux.HandleFunc("GET /api/registros", authed(regH.List))
	mux.HandleFunc("GET /api/registros/export", authedRoles(managers, exportH.ExportRegistros))
	mux.HandleFunc("POST /api/registros/movimiento-directo", authed(regH.CreateDirectMovement))
	mux.HandleFunc("PATCH /api/registros/{id}/nota", authed(regH.UpdateNota))

	// Historial de cambios / auditoría (solo jefe_almacen y asistente)
	mux.HandleFunc("GET /api/auditoria", authedRoles(managers, auditH.List))

	// Server-Sent Events (no short write deadline)
	mux.HandleFunc("GET /api/events", requireAuth(deps.Cfg, deps.AuthSvc, sseH.Stream))

	// Unknown /api/* routes return JSON 404 instead of SPA index.html
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, domain.NewAppError(domain.ErrNotFound, "ROUTE_NOT_FOUND", "Endpoint no encontrado."))
	})

	// Static React SPA fallback
	mux.Handle("/", spaHandler(deps.Cfg.StaticDir))

	var handler http.Handler = mux
	handler = corsMiddleware(deps.Cfg.AllowedOrigin, handler)
	handler = securityHeadersMiddleware(handler)
	handler = loggingMiddleware(handler)
	handler = recoverMiddleware(handler)
	return handler
}

func spaHandler(staticDir string) http.Handler {
	cleanRoot := filepath.Clean(staticDir)
	indexPath := filepath.Join(cleanRoot, "index.html")
	fileServer := http.FileServer(http.Dir(cleanRoot))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, domain.NewAppError(domain.ErrNotFound, "ROUTE_NOT_FOUND", "Ruta no encontrada."))
			return
		}

		// Prevent directory traversal outside staticDir.
		relPath := strings.TrimPrefix(filepath.Clean("/"+r.URL.Path), string(filepath.Separator))
		if relPath == "" {
			relPath = "index.html"
		}
		target := filepath.Join(cleanRoot, relPath)

		info, err := os.Stat(target)
		if err == nil && !info.IsDir() {
			if relPath != "index.html" && strings.HasPrefix(filepath.ToSlash(relPath), "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			fileServer.ServeHTTP(w, r)
			return
		}

		if _, idxErr := os.Stat(indexPath); idxErr != nil {
			http.Error(w, "Frontend build not found. Run `npm run build` in frontend/ or set STATIC_DIR.", http.StatusNotFound)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, indexPath)
	})
}
