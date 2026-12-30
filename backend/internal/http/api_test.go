package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"farmacia-inventario/backend/internal/config"
	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
	"farmacia-inventario/backend/internal/events"
	httpapi "farmacia-inventario/backend/internal/http"
	"farmacia-inventario/backend/internal/repository"
	"farmacia-inventario/backend/internal/service"
)

type testEnv struct {
	server *httptest.Server
	hub    *events.Hub
	cfg    config.Config
	db     *db.DB
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()
	staticDir := filepath.Join(tmp, "dist")
	if err := os.MkdirAll(staticDir, 0o755); err != nil {
		t.Fatalf("mkdir static: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), []byte("<html>SPA</html>"), 0o644); err != nil {
		t.Fatalf("write index: %v", err)
	}

	database, err := db.Open(ctx, filepath.Join(tmp, "farmacia.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	if err := database.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := database.BootstrapAdmin(ctx, 10000001, "Jefe Principal"); err != nil {
		t.Fatalf("bootstrap admin: %v", err)
	}

	cfg := config.Config{
		Port:                "0",
		DBPath:              filepath.Join(tmp, "farmacia.db"),
		StaticDir:           staticDir,
		CookieName:          "farmacia_session",
		CookieSecure:        false,
		SessionTTL:          30 * 24 * time.Hour,
		SessionRefreshAfter: 24 * time.Hour,
	}

	hub := events.NewHub()
	authRepo := repository.NewAuthRepository()
	userRepo := repository.NewUsuarioRepository()
	medRepo := repository.NewMedicamentoRepository()
	loteRepo := repository.NewLoteRepository()
	pedRepo := repository.NewPedidoRepository()
	regRepo := repository.NewRegistroRepository()
	auditRepo := repository.NewAuditRepository()

	authSvc := service.NewAuthService(database, authRepo, userRepo, hub, cfg.SessionTTL, cfg.SessionRefreshAfter)
	userSvc := service.NewUsuarioService(database, userRepo, authRepo, hub)
	medSvc := service.NewMedicamentoService(database, medRepo, hub)
	loteSvc := service.NewLoteService(database, loteRepo, medRepo, regRepo, hub)
	pedSvc := service.NewPedidoService(database, pedRepo, loteRepo, regRepo, hub)
	regSvc := service.NewRegistroService(database, regRepo, loteRepo, hub)
	exportSvc := service.NewExportService(database, loteRepo, regRepo)
	auditSvc := service.NewAuditService(database, auditRepo)
	limiter := service.NewRateLimiter(1000, time.Minute)

	router := httpapi.NewRouter(httpapi.Dependencies{
		Cfg:       cfg,
		DB:        database,
		Hub:       hub,
		AuthSvc:   authSvc,
		UserSvc:   userSvc,
		MedSvc:    medSvc,
		LoteSvc:   loteSvc,
		PedSvc:    pedSvc,
		RegSvc:    regSvc,
		ExportSvc: exportSvc,
		AuditSvc:  auditSvc,
		Limiter:   limiter,
	})

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &testEnv{
		server: srv,
		hub:    hub,
		cfg:    cfg,
		db:     database,
	}
}

func doJSON(t *testing.T, client *http.Client, method, url string, body any, cookie *http.Cookie) (*http.Response, []byte) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do req %s %s: %v", method, url, err)
	}
	var out bytes.Buffer
	_, _ = out.ReadFrom(resp.Body)
	_ = resp.Body.Close()
	return resp, out.Bytes()
}

func findCookie(resp *http.Response, name string) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestEndToEndAuthRBACConcurrencyAndSSE(t *testing.T) {
	env := setupTestEnv(t)
	client := env.server.Client()

	// 1. Bootstrap admin two-step login & password setup
	resp, body := doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/start", map[string]any{"ci": 10000001}, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "needs_password_setup") {
		t.Fatalf("expected needs_password_setup, got %d: %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
		"ci":       10000001,
		"password": "PasswordSegura1",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("setup-password failed %d: %s", resp.StatusCode, body)
	}
	bossCookie := findCookie(resp, env.cfg.CookieName)
	if bossCookie == nil || !bossCookie.HttpOnly {
		t.Fatalf("expected HttpOnly session cookie, got %+v", bossCookie)
	}
	if strings.Contains(string(body), "password_hash") {
		t.Fatalf("password_hash leaked in setup-password response")
	}

	// Second login/setup-password attempt must fail with 409
	resp, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
		"ci":       10000001,
		"password": "OtraPassword1",
	}, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate password setup, got %d", resp.StatusCode)
	}

	// Empty pedidos must return 200 [] (not 404)
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/pedidos", nil, bossCookie)
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "[]" {
		t.Fatalf("expected 200 [], got %d: %s", resp.StatusCode, body)
	}

	// Subscribe to SSE hub BEFORE request to confirm solicitud.created notification + role filtering
	managerSub := env.hub.Subscribe(domain.RoleJefeAlmacen)
	defer env.hub.Unsubscribe(managerSub)
	personalSub := env.hub.Subscribe(domain.RolePersonal)
	defer env.hub.Unsubscribe(personalSub)

	// 2. Account request -> pending -> approve as personal & asistente
	resp, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/request", map[string]any{
		"nombre": "Ana Personal",
		"ci":     20000002,
	}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("request personal failed: %d", resp.StatusCode)
	}
	select {
	case ev := <-managerSub.Ch:
		if ev.Name != events.EventSolicitudCreated || !strings.Contains(ev.Message, "Ana Personal") {
			t.Fatalf("expected solicitud.created with name, got %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatalf("manager did not receive solicitud.created")
	}
	select {
	case ev := <-personalSub.Ch:
		t.Fatalf("personal must NOT receive manager-only event %+v", ev)
	default:
	}

	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/start", map[string]any{"ci": 20000002}, nil)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(body), "ACCOUNT_PENDING") {
		t.Fatalf("expected 403 ACCOUNT_PENDING, got %d: %s", resp.StatusCode, body)
	}

	// Drain solicitudes.updated emitted during request creation
	select {
	case <-managerSub.Ch:
	default:
	}

	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/requests/20000002/approve", map[string]any{
		"cargo": domain.RolePersonal,
	}, bossCookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("approve personal failed %d: %s", resp.StatusCode, body)
	}

	// Verify manager receives solicitudes.updated while personal does NOT
	select {
	case ev := <-managerSub.Ch:
		if ev.Name != events.EventSolicitudesUpdated {
			t.Fatalf("expected solicitudes.updated, got %s", ev.Name)
		}
	case <-time.After(time.Second):
		t.Fatalf("manager did not receive solicitudes.updated")
	}
	select {
	case ev := <-personalSub.Ch:
		if ev.Name == events.EventSolicitudesUpdated {
			t.Fatalf("personal must NOT receive solicitudes.updated")
		}
	default:
	}

	// Personal sets password and logs in
	resp, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
		"ci":       20000002,
		"password": "PersonalPass1",
	}, nil)
	personalCookie := findCookie(resp, env.cfg.CookieName)
	if resp.StatusCode != http.StatusOK || personalCookie == nil {
		t.Fatalf("personal setup-password failed: %d", resp.StatusCode)
	}

	// 3. RBAC checks for personal
	resp, _ = doJSON(t, client, http.MethodGet, env.server.URL+"/api/auth/requests", nil, personalCookie)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("personal should not list requests, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, client, http.MethodGet, env.server.URL+"/api/usuarios", nil, personalCookie)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("personal should not list users, got %d", resp.StatusCode)
	}

	// Personal CAN create medicamento and search by alt_nombre
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/meds", map[string]any{
		"nombre":     "Acetaminofén",
		"alt_nombre": "Paracetamol",
		"tipo":       "Tableta",
	}, personalCookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("personal create med failed %d: %s", resp.StatusCode, body)
	}
	var med domain.Medicamento
	if err := json.Unmarshal(body, &med); err != nil {
		t.Fatalf("unmarshal med: %v", err)
	}

	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/meds/search?q=paracet", nil, personalCookie)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Acetaminofén") {
		t.Fatalf("search by alt_nombre failed %d: %s", resp.StatusCode, body)
	}

	// Personal CAN create lote (initial stock creates initial registro)
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/lotes", map[string]any{
		"medicamento_id": med.ID,
		"codigo":         "L-2026-A",
		"concentracion":  "500mg",
		"vencimiento":    "2027-06",
		"cantidad":       10,
	}, personalCookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("personal create lote failed %d: %s", resp.StatusCode, body)
	}
	var lote domain.Lote
	if err := json.Unmarshal(body, &lote); err != nil {
		t.Fatalf("unmarshal lote: %v", err)
	}
	if lote.Vencimiento == nil || *lote.Vencimiento != "2027-06-01" {
		t.Fatalf("expected normalized date 2027-06-01, got %v", lote.Vencimiento)
	}

	// Personal CAN create pedido
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/pedidos", map[string]any{
		"items": []map[string]any{{"medicamento_id": med.ID, "lote_id": lote.ID, "cantidad": 3}},
	}, personalCookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("personal should be allowed to create pedido, got %d: %s", resp.StatusCode, body)
	}
	var createdPedidos []domain.Pedido
	if err := json.Unmarshal(body, &createdPedidos); err != nil || len(createdPedidos) != 1 {
		t.Fatalf("expected 1 created pedido, err=%v body=%s", err, body)
	}
	pedido := createdPedidos[0]

	// Personal CAN modify pending pedido cantidad
	resp, body = doJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/pedidos/%d", env.server.URL, pedido.ID), map[string]any{
		"cantidad":         4,
		"expected_version": pedido.Version,
	}, personalCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("personal patch pedido failed %d: %s", resp.StatusCode, body)
	}

	// Personal CANNOT reject pedido
	resp, _ = doJSON(t, client, http.MethodPost, fmt.Sprintf("%s/api/pedidos/%d/rechazar", env.server.URL, pedido.ID), map[string]any{
		"expected_version": pedido.Version + 1,
	}, personalCookie)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("personal must not reject pedido, got %d", resp.StatusCode)
	}

	// 4. Concurrency test: two simultaneous deductions with the same expected_version
	var wg sync.WaitGroup
	statuses := make([]int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r, _ := doJSON(t, client, http.MethodPost, env.server.URL+"/api/registros/movimiento-directo", map[string]any{
				"medicamento_id":   med.ID,
				"lote_id":          lote.ID,
				"expected_version": lote.Version,
				"entrada":          0,
				"salida":           6,
				"nota":             fmt.Sprintf("Salida concurrente %d", idx),
			}, personalCookie)
			statuses[idx] = r.StatusCode
		}(i)
	}
	wg.Wait()

	okCount := 0
	conflictCount := 0
	for _, st := range statuses {
		if st == http.StatusCreated {
			okCount++
		} else if st == http.StatusConflict {
			conflictCount++
		}
	}
	if okCount != 1 || conflictCount != 1 {
		t.Fatalf("expected exactly one 201 and one 409, got %v", statuses)
	}

	// Verify stock is 4 (10 - 6) and cannot go negative
	resp, body = doJSON(t, client, http.MethodGet, fmt.Sprintf("%s/api/meds/%d/lotes", env.server.URL, med.ID), nil, personalCookie)
	var lotes []domain.Lote
	_ = json.Unmarshal(body, &lotes)
	if len(lotes) != 1 || lotes[0].Cantidad != 4 || lotes[0].Version != 2 {
		t.Fatalf("unexpected lote state after concurrent update: %+v", lotes)
	}

	// Personal CAN update note on existing registro
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/registros", nil, personalCookie)
	var regs []domain.Registro
	_ = json.Unmarshal(body, &regs)
	if len(regs) < 2 {
		t.Fatalf("expected at least 2 registros (initial + movement), got %d", len(regs))
	}
	resp, body = doJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/registros/%d/nota", env.server.URL, regs[0].ID), map[string]any{
		"nota": "Nota actualizada por personal",
	}, personalCookie)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Nota actualizada por personal") {
		t.Fatalf("update nota failed %d: %s", resp.StatusCode, body)
	}

	// 5. Last jefe_almacen protection
	activoFalse := false
	resp, body = doJSON(t, client, http.MethodPatch, env.server.URL+"/api/usuarios/10000001", map[string]any{
		"activo": activoFalse,
	}, bossCookie)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), "LAST_ADMIN") {
		t.Fatalf("expected 409 LAST_ADMIN, got %d: %s", resp.StatusCode, body)
	}

	// 6. SPA fallback vs unknown API route
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/no-existe", nil, bossCookie)
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(body), "ROUTE_NOT_FOUND") {
		t.Fatalf("expected JSON 404 for unknown /api route, got %d: %s", resp.StatusCode, body)
	}
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/inventario", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "SPA") {
		t.Fatalf("expected SPA index.html fallback, got %d: %s", resp.StatusCode, body)
	}

	// 7. Logout invalidates cookie
	resp, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/logout", nil, bossCookie)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout failed: %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, client, http.MethodGet, env.server.URL+"/api/auth/me", nil, bossCookie)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", resp.StatusCode)
	}
}

func TestPedidosCreateStockChecksEditAndAcceptSameLote(t *testing.T) {
	env := setupTestEnv(t)
	client := env.server.Client()

	// Setup boss session
	resp, _ := doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
		"ci":       10000001,
		"password": "PasswordSegura1",
	}, nil)
	bossCookie := findCookie(resp, env.cfg.CookieName)
	if resp.StatusCode != http.StatusOK || bossCookie == nil {
		t.Fatalf("boss setup-password failed: %d", resp.StatusCode)
	}

	// Create medicamento + one lote with stock 10 and one lote with stock 0
	resp, body := doJSON(t, client, http.MethodPost, env.server.URL+"/api/meds", map[string]any{
		"nombre": "Ibuprofeno",
		"tipo":   "Tableta",
	}, bossCookie)
	var med domain.Medicamento
	if err := json.Unmarshal(body, &med); err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create med failed %d: %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/lotes", map[string]any{
		"medicamento_id": med.ID,
		"codigo":         "IBU-10",
		"cantidad":       10,
	}, bossCookie)
	var lote10 domain.Lote
	if err := json.Unmarshal(body, &lote10); err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create lote10 failed %d: %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/lotes", map[string]any{
		"medicamento_id": med.ID,
		"codigo":         "IBU-0",
		"cantidad":       0,
	}, bossCookie)
	var lote0 domain.Lote
	if err := json.Unmarshal(body, &lote0); err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("create lote0 failed %d: %s", resp.StatusCode, body)
	}

	// Creating pedido with zero-stock lote must fail with 409 ZERO_STOCK
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/pedidos", map[string]any{
		"items": []map[string]any{{"medicamento_id": med.ID, "lote_id": lote0.ID, "cantidad": 1}},
	}, bossCookie)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), "ZERO_STOCK") {
		t.Fatalf("expected 409 ZERO_STOCK, got %d: %s", resp.StatusCode, body)
	}

	// Creating pedido exceeding stock across items must fail with 409 INSUFFICIENT_STOCK
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/pedidos", map[string]any{
		"items": []map[string]any{
			{"medicamento_id": med.ID, "lote_id": lote10.ID, "cantidad": 7},
			{"medicamento_id": med.ID, "lote_id": lote10.ID, "cantidad": 4},
		},
	}, bossCookie)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), "INSUFFICIENT_STOCK") {
		t.Fatalf("expected 409 INSUFFICIENT_STOCK, got %d: %s", resp.StatusCode, body)
	}

	// Create two valid pedidos referencing the same lote (6 + 4 = 10)
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/pedidos", map[string]any{
		"items": []map[string]any{
			{"medicamento_id": med.ID, "lote_id": lote10.ID, "cantidad": 6},
			{"medicamento_id": med.ID, "lote_id": lote10.ID, "cantidad": 4},
		},
	}, bossCookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create two pedidos failed %d: %s", resp.StatusCode, body)
	}

	// GET /api/pedidos must include stock_actual and lote_version
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/pedidos?estado=pendiente", nil, bossCookie)
	var pedidos []domain.Pedido
	if err := json.Unmarshal(body, &pedidos); err != nil || len(pedidos) != 2 {
		t.Fatalf("expected 2 pending pedidos, got %d: %s", resp.StatusCode, body)
	}
	if pedidos[0].StockActual != 10 || pedidos[0].LoteVersion != 1 {
		t.Fatalf("expected stock_actual=10 and lote_version=1, got %+v", pedidos[0])
	}

	// Edit first pedido cantidad from 4 to 3 (version bumps 1 -> 2)
	resp, body = doJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/pedidos/%d", env.server.URL, pedidos[0].ID), map[string]any{
		"cantidad":         3,
		"expected_version": pedidos[0].Version,
	}, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch pedido failed %d: %s", resp.StatusCode, body)
	}
	var edited domain.Pedido
	_ = json.Unmarshal(body, &edited)
	if edited.Cantidad != 3 || edited.Version != 2 {
		t.Fatalf("unexpected edited pedido: %+v", edited)
	}

	// Stale version edit must return 409 VERSION_CONFLICT
	resp, body = doJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/pedidos/%d", env.server.URL, pedidos[0].ID), map[string]any{
		"cantidad":         2,
		"expected_version": 1,
	}, bossCookie)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), "VERSION_CONFLICT") {
		t.Fatalf("expected 409 VERSION_CONFLICT, got %d: %s", resp.StatusCode, body)
	}

	// Accept BOTH pedidos on the same lote atomically (3 + 6 = 9 -> 1 remaining)
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/pedidos/aceptar", map[string]any{
		"movimientos": []map[string]any{
			{
				"id":                      edited.ID,
				"expected_pedido_version": edited.Version,
				"expected_lote_version":   edited.LoteVersion,
				"entrada":                 0,
				"salida":                  edited.Cantidad,
				"nota":                    "",
			},
			{
				"id":                      pedidos[1].ID,
				"expected_pedido_version": pedidos[1].Version,
				"expected_lote_version":   pedidos[1].LoteVersion,
				"entrada":                 0,
				"salida":                  pedidos[1].Cantidad,
				"nota":                    "Entrega turno mañana",
			},
		},
	}, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("accept both pedidos on same lote failed %d: %s", resp.StatusCode, body)
	}

	// Verify stock is 1 (10 - 3 - 6) and version incremented twice (1 -> 3)
	resp, body = doJSON(t, client, http.MethodGet, fmt.Sprintf("%s/api/meds/%d/lotes", env.server.URL, med.ID), nil, bossCookie)
	var lotes []domain.Lote
	_ = json.Unmarshal(body, &lotes)
	var updatedLote domain.Lote
	for _, l := range lotes {
		if l.ID == lote10.ID {
			updatedLote = l
		}
	}
	if updatedLote.Cantidad != 1 || updatedLote.Version != 3 {
		t.Fatalf("expected lote10 cantidad=1 version=3, got %+v", updatedLote)
	}

	// Verify registros created with default note and custom note
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/registros", nil, bossCookie)
	var regs []domain.Registro
	_ = json.Unmarshal(body, &regs)
	foundDefault := false
	foundCustom := false
	for _, r := range regs {
		if r.Nota == fmt.Sprintf("Salida por pedido #%d", edited.ID) && r.Salida == 3 {
			foundDefault = true
		}
		if r.Nota == "Entrega turno mañana" && r.Salida == 6 {
			foundCustom = true
		}
	}
	if !foundDefault || !foundCustom {
		t.Fatalf("expected both salida registros, got %+v", regs)
	}

	// Verify both pedidos moved to completado
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/pedidos?estado=completado", nil, bossCookie)
	var completed []domain.Pedido
	_ = json.Unmarshal(body, &completed)
	if len(completed) != 2 {
		t.Fatalf("expected 2 completado pedidos, got %d", len(completed))
	}
}

func TestLotesUltimoSalidaPorConcentracion(t *testing.T) {
	env := setupTestEnv(t)
	client := env.server.Client()

	resp, body := doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
		"ci":               10000001,
		"password":         "ClaveSegura1",
		"confirm_password": "ClaveSegura1",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("boss setup failed %d: %s", resp.StatusCode, body)
	}
	bossCookie := findCookie(resp, env.cfg.CookieName)
	if bossCookie == nil {
		t.Fatalf("missing session cookie")
	}

	// Create Cloruro de Sodio with two concentrations (0.9% and 0.45%), two lotes each
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/meds", map[string]any{
		"nombre": "Cloruro de Sodio",
		"tipo":   "Solución",
	}, bossCookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create med failed %d: %s", resp.StatusCode, body)
	}
	var med domain.Medicamento
	_ = json.Unmarshal(body, &med)

	createLote := func(codigo, conc string, cantidad int) domain.Lote {
		resp, body := doJSON(t, client, http.MethodPost, env.server.URL+"/api/lotes", map[string]any{
			"medicamento_id": med.ID,
			"codigo":         codigo,
			"concentracion":  conc,
			"cantidad":       cantidad,
		}, bossCookie)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create lote %s failed %d: %s", codigo, resp.StatusCode, body)
		}
		var l domain.Lote
		_ = json.Unmarshal(body, &l)
		return l
	}

	l09A := createLote("CL09-A", "0.9%", 50)
	l09B := createLote("CL09-B", "0.9%", 50)
	l045A := createLote("CL45-A", "0.45%", 40)
	l045B := createLote("CL45-B", "0.45%", 40)

	// Initially no salidas -> none marked ultimo_salida
	resp, body = doJSON(t, client, http.MethodGet, fmt.Sprintf("%s/api/meds/%d/lotes", env.server.URL, med.ID), nil, bossCookie)
	var lotes []domain.Lote
	_ = json.Unmarshal(body, &lotes)
	for _, l := range lotes {
		if l.UltimoSalida {
			t.Fatalf("expected no ultimo_salida before any salida, got %+v", l)
		}
	}

	// Perform salida on CL09-A and CL45-A
	for _, item := range []domain.Lote{l09A, l045A} {
		resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/registros/movimiento-directo", map[string]any{
			"medicamento_id":   med.ID,
			"lote_id":          item.ID,
			"expected_version": item.Version,
			"entrada":          0,
			"salida":           5,
			"nota":             "Salida prueba",
		}, bossCookie)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("movimiento-directo for %s failed %d: %s", item.Codigo, resp.StatusCode, body)
		}
	}

	// Both CL09-A (0.9%) and CL45-A (0.45%) should be marked ultimo_salida=true
	resp, body = doJSON(t, client, http.MethodGet, fmt.Sprintf("%s/api/meds/%d/lotes", env.server.URL, med.ID), nil, bossCookie)
	lotes = nil
	_ = json.Unmarshal(body, &lotes)
	flags := make(map[string]bool)
	for _, l := range lotes {
		flags[l.Codigo] = l.UltimoSalida
	}
	if !flags[l09A.Codigo] || flags[l09B.Codigo] || !flags[l045A.Codigo] || flags[l045B.Codigo] {
		t.Fatalf("expected CL09-A and CL45-A marked ultimo_salida, got %+v", flags)
	}

	// Perform newer salida on CL09-B -> flag for 0.9% moves to CL09-B while 0.45% stays on CL45-A
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/registros/movimiento-directo", map[string]any{
		"medicamento_id":   med.ID,
		"lote_id":          l09B.ID,
		"expected_version": l09B.Version,
		"entrada":          0,
		"salida":           3,
		"nota":             "Salida más reciente 0.9%",
	}, bossCookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("movimiento-directo for CL09-B failed %d: %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, client, http.MethodGet, fmt.Sprintf("%s/api/meds/%d/lotes", env.server.URL, med.ID), nil, bossCookie)
	lotes = nil
	_ = json.Unmarshal(body, &lotes)
	flags = make(map[string]bool)
	for _, l := range lotes {
		flags[l.Codigo] = l.UltimoSalida
	}
	if flags[l09A.Codigo] || !flags[l09B.Codigo] || !flags[l045A.Codigo] || flags[l045B.Codigo] {
		t.Fatalf("expected CL09-B and CL45-A marked ultimo_salida, got %+v", flags)
	}
}

func TestVencimientosAndBlockExpiredPedido(t *testing.T) {
	env := setupTestEnv(t)
	client := env.server.Client()

	resp, body := doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
		"ci":               10000001,
		"password":         "ClaveSegura1",
		"confirm_password": "ClaveSegura1",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("boss setup failed %d: %s", resp.StatusCode, body)
	}
	bossCookie := findCookie(resp, env.cfg.CookieName)

	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/meds", map[string]any{
		"nombre": "Ceftriaxona",
		"tipo":   "Ampolla",
	}, bossCookie)
	var med domain.Medicamento
	_ = json.Unmarshal(body, &med)

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	expiredDate := today.AddDate(0, 0, -5).Format("2006-01-02")
	soonDate := today.AddDate(0, 0, 15).Format("2006-01-02")
	farDate := today.AddDate(0, 0, 90).Format("2006-01-02")

	createLote := func(codigo, venc string, qty int) domain.Lote {
		resp, body := doJSON(t, client, http.MethodPost, env.server.URL+"/api/lotes", map[string]any{
			"medicamento_id": med.ID,
			"codigo":         codigo,
			"concentracion":  "1g",
			"vencimiento":    venc,
			"cantidad":       qty,
		}, bossCookie)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create lote %s failed %d: %s", codigo, resp.StatusCode, body)
		}
		var l domain.Lote
		_ = json.Unmarshal(body, &l)
		return l
	}

	lExpired := createLote("CEF-VENC", expiredDate, 20)
	_ = createLote("CEF-ZERO", expiredDate, 0) // zero-stock must not appear in vencimientos
	lSoon := createLote("CEF-SOON", soonDate, 30)
	_ = createLote("CEF-FAR", farDate, 40)

	// 1. GET /api/lotes/vencimientos returns separated vencidos and por_vencer
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/lotes/vencimientos?days=30", nil, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET vencimientos failed %d: %s", resp.StatusCode, body)
	}
	var venc domain.VencimientosResponse
	if err := json.Unmarshal(body, &venc); err != nil {
		t.Fatalf("unmarshal vencimientos: %v", err)
	}
	if len(venc.Vencidos) != 1 || venc.Vencidos[0].Codigo != "CEF-VENC" || venc.Vencidos[0].DiasRestantes != -5 {
		t.Fatalf("unexpected vencidos: %+v", venc.Vencidos)
	}
	if len(venc.PorVencer) != 1 || venc.PorVencer[0].Codigo != "CEF-SOON" || venc.PorVencer[0].DiasRestantes != 15 {
		t.Fatalf("unexpected por_vencer: %+v", venc.PorVencer)
	}

	// 2. Ordering an expired lote must be blocked with 400 LOTE_EXPIRED
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/pedidos", map[string]any{
		"items": []map[string]any{
			{"medicamento_id": med.ID, "lote_id": lExpired.ID, "cantidad": 5},
		},
	}, bossCookie)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "LOTE_EXPIRED") {
		t.Fatalf("expected 400 LOTE_EXPIRED for expired lote, got %d: %s", resp.StatusCode, body)
	}

	// 3. Ordering a non-expired soon lote succeeds
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/pedidos", map[string]any{
		"items": []map[string]any{
			{"medicamento_id": med.ID, "lote_id": lSoon.ID, "cantidad": 5},
		},
	}, bossCookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 for non-expired lote, got %d: %s", resp.StatusCode, body)
	}
}

func TestLoteBarcodeLookupAndHistory(t *testing.T) {
	env := setupTestEnv(t)
	client := env.server.Client()

	resp, body := doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
		"ci":               10000001,
		"password":         "ClaveSegura1",
		"confirm_password": "ClaveSegura1",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("boss setup failed %d: %s", resp.StatusCode, body)
	}
	bossCookie := findCookie(resp, env.cfg.CookieName)

	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/meds", map[string]any{
		"nombre": "Aciclovir",
		"tipo":   "Ampolla",
	}, bossCookie)
	var med domain.Medicamento
	_ = json.Unmarshal(body, &med)

	// Create lote without barcode
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/lotes", map[string]any{
		"medicamento_id": med.ID,
		"codigo":         "ACV-01",
		"concentracion":  "1gr",
		"cantidad":       100,
	}, bossCookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create lote failed %d: %s", resp.StatusCode, body)
	}
	var lote domain.Lote
	_ = json.Unmarshal(body, &lote)

	// Attach barcode afterwards via PATCH
	resp, body = doJSON(t, client, http.MethodPatch, fmt.Sprintf("%s/api/lotes/%d/codigo-barras", env.server.URL, lote.ID), map[string]any{
		"codigo_barras": "7591234567890",
	}, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch codigo-barras failed %d: %s", resp.StatusCode, body)
	}
	var updated domain.Lote
	_ = json.Unmarshal(body, &updated)
	if updated.CodigoBarras == nil || *updated.CodigoBarras != "7591234567890" {
		t.Fatalf("expected barcode 7591234567890, got %+v", updated.CodigoBarras)
	}

	// Lookup by barcode returns lote + medicamento
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/lotes/lookup?code=7591234567890", nil, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("lookup failed %d: %s", resp.StatusCode, body)
	}
	var lookup domain.LoteLookupResult
	_ = json.Unmarshal(body, &lookup)
	if lookup.Lote.ID != lote.ID || lookup.Medicamento.Nombre != "Aciclovir" {
		t.Fatalf("unexpected lookup result: %+v", lookup)
	}

	// Create a direct movement (physical adjustment) and verify GET /api/lotes/{id}/registros
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/registros/movimiento-directo", map[string]any{
		"medicamento_id":   med.ID,
		"lote_id":          lote.ID,
		"expected_version": lote.Version,
		"entrada":          0,
		"salida":           2,
		"nota":             "[Ajuste físico] Rotura (stock: 100 -> 98)",
	}, bossCookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("direct movement failed %d: %s", resp.StatusCode, body)
	}

	resp, body = doJSON(t, client, http.MethodGet, fmt.Sprintf("%s/api/lotes/%d/registros", env.server.URL, lote.ID), nil, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list lote registros failed %d: %s", resp.StatusCode, body)
	}
	var regs []domain.Registro
	_ = json.Unmarshal(body, &regs)
	if len(regs) != 2 {
		t.Fatalf("expected 2 registros for lote (initial + adjustment), got %d: %+v", len(regs), regs)
	}
}

func TestAuditLogRBACAndEntries(t *testing.T) {
	env := setupTestEnv(t)
	client := env.server.Client()

	// Boss setup
	resp, body := doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
		"ci":               10000001,
		"password":         "ClaveSegura1",
		"confirm_password": "ClaveSegura1",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("boss setup failed %d: %s", resp.StatusCode, body)
	}
	bossCookie := findCookie(resp, env.cfg.CookieName)

	// Request & approve a personal user -> generates usuario_aprobado audit entry
	_, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/request", map[string]any{
		"nombre": "Personal Audit",
		"ci":     50000001,
	}, nil)
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/requests/50000001/approve", map[string]any{
		"cargo": "personal",
	}, bossCookie)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("approve failed %d: %s", resp.StatusCode, body)
	}

	resp, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
		"ci":               50000001,
		"password":         "ClaveSegura1",
		"confirm_password": "ClaveSegura1",
	}, nil)
	personalCookie := findCookie(resp, env.cfg.CookieName)

	// Personal receives 403 on GET /api/auditoria
	resp, _ = doJSON(t, client, http.MethodGet, env.server.URL+"/api/auditoria", nil, personalCookie)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for personal on /api/auditoria, got %d", resp.StatusCode)
	}

	// Boss updates role -> generates usuario_actualizado
	resp, body = doJSON(t, client, http.MethodPatch, env.server.URL+"/api/usuarios/50000001", map[string]any{
		"cargo": "asistente",
	}, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update role failed %d: %s", resp.StatusCode, body)
	}

	// Boss resets password -> generates password_reseteado
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/usuarios/50000001/reset-password", nil, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reset password failed %d: %s", resp.StatusCode, body)
	}

	// Boss lists /api/auditoria -> contains all 3 actions
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/auditoria", nil, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/auditoria failed %d: %s", resp.StatusCode, body)
	}
	var entries []domain.AuditEntry
	if err := json.Unmarshal(body, &entries); err != nil {
		t.Fatalf("unmarshal audit entries: %v", err)
	}
	seen := make(map[string]bool)
	for _, e := range entries {
		seen[e.Accion] = true
	}
	for _, want := range []string{"usuario_aprobado", "usuario_actualizado", "password_reseteado"} {
		if !seen[want] {
			t.Fatalf("expected audit action %q in %+v", want, entries)
		}
	}
}
