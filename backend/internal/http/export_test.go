package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"farmacia-inventario/backend/internal/domain"
)

func TestExportInventoryExcelRBACAndGrouping(t *testing.T) {
	env := setupTestEnv(t)
	client := env.server.Client()

	// 1. Unauthenticated request must fail with 401
	resp, _ := doJSON(t, client, http.MethodGet, env.server.URL+"/api/inventario/export", nil, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", resp.StatusCode)
	}

	// Setup boss session
	resp, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
		"ci":       10000001,
		"password": "PasswordSegura1",
	}, nil)
	bossCookie := findCookie(resp, env.cfg.CookieName)
	if resp.StatusCode != http.StatusOK || bossCookie == nil {
		t.Fatalf("boss setup-password failed: %d", resp.StatusCode)
	}

	// Create asistente and personal accounts
	createAndLogin := func(nombre string, ci int64, cargo string) *http.Cookie {
		r, _ := doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/request", map[string]any{
			"nombre": nombre,
			"ci":     ci,
		}, nil)
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("request %s failed: %d", nombre, r.StatusCode)
		}
		r, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/requests/"+jsonNum(ci)+"/approve", map[string]any{
			"cargo": cargo,
		}, bossCookie)
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("approve %s failed: %d", nombre, r.StatusCode)
		}
		r, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
			"ci":       ci,
			"password": "PasswordSegura1",
		}, nil)
		c := findCookie(r, env.cfg.CookieName)
		if r.StatusCode != http.StatusOK || c == nil {
			t.Fatalf("login %s failed: %d", nombre, r.StatusCode)
		}
		return c
	}

	asistenteCookie := createAndLogin("Luis Asistente", 20000001, domain.RoleAsistente)
	personalCookie := createAndLogin("Maria Personal", 20000002, domain.RolePersonal)

	// 2. Personal must receive 403 FORBIDDEN
	resp, _ = doJSON(t, client, http.MethodGet, env.server.URL+"/api/inventario/export", nil, personalCookie)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for personal, got %d", resp.StatusCode)
	}

	// Seed inventory covering:
	// - Same medication name + tipo with DIFFERENT concentrations (Vancomicina 500mg vs 1gr)
	// - Same medication name with DIFFERENT types (Heparina Ampolla vs Solución)
	// - alt_nombre that must NOT appear in the exported Excel
	// - Zero-stock lote that must NOT appear in the exported Excel
	// - Medication with ONLY zero-stock / no lotes (must NOT appear)
	createMed := func(nombre, alt, tipo string) domain.Medicamento {
		var altPtr *string
		if alt != "" {
			altPtr = &alt
		}
		r, body := doJSON(t, client, http.MethodPost, env.server.URL+"/api/meds", map[string]any{
			"nombre":     nombre,
			"alt_nombre": altPtr,
			"tipo":       tipo,
		}, bossCookie)
		var m domain.Medicamento
		if err := json.Unmarshal(body, &m); err != nil || r.StatusCode != http.StatusCreated {
			t.Fatalf("create med %s failed %d: %s", nombre, r.StatusCode, body)
		}
		return m
	}

	createLote := func(medID int64, codigo, conc, venc string, qty int) {
		r, body := doJSON(t, client, http.MethodPost, env.server.URL+"/api/lotes", map[string]any{
			"medicamento_id": medID,
			"codigo":         codigo,
			"concentracion":  conc,
			"vencimiento":    venc,
			"cantidad":       qty,
		}, bossCookie)
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("create lote %s failed %d: %s", codigo, r.StatusCode, body)
		}
	}

	vanco := createMed("Vancomicina", "SECRET_ALT_VANCO", "Ampolla")
	createLote(vanco.ID, "VAN-001", "500mg", "2027-06-30", 100)
	createLote(vanco.ID, "VAN-002", "500mg", "2027-11-15", 50)
	createLote(vanco.ID, "VAN-ZERO", "500mg", "2027-12-01", 0)
	createLote(vanco.ID, "VAN-900", "1gr", "2028-02-01", 40)

	heparinaAmp := createMed("Heparina", "SECRET_ALT_HEP_AMP", "Ampolla")
	createLote(heparinaAmp.ID, "HEP-A1", "5000UI/ml", "2027-08-10", 80)

	heparinaSol := createMed("Heparina", "SECRET_ALT_HEP_SOL", "Solución")
	createLote(heparinaSol.ID, "HEP-S1", "25000UI/5ml", "2027-09-20", 20)

	agotado := createMed("Omeprazol", "SECRET_ALT_OMEP", "Cápsula")
	createLote(agotado.ID, "OME-0", "20mg", "2027-10-01", 0)

	sinLotes := createMed("Loratadina", "SECRET_ALT_LORA", "Tableta")
	_ = sinLotes

	// 3. Both jefe_almacen and asistente can download the Excel file
	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
	}{
		{"jefe_almacen", bossCookie},
		{"asistente", asistenteCookie},
	} {
		r, body := doJSON(t, client, http.MethodGet, env.server.URL+"/api/inventario/export", nil, tc.cookie)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("%s export failed: %d", tc.name, r.StatusCode)
		}
		if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "spreadsheetml.sheet") {
			t.Fatalf("unexpected Content-Type for %s: %q", tc.name, ct)
		}
		if cd := r.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment;") || !strings.Contains(cd, ".xlsx") {
			t.Fatalf("unexpected Content-Disposition for %s: %q", tc.name, cd)
		}

		f, err := excelize.OpenReader(bytes.NewReader(body))
		if err != nil {
			t.Fatalf("open exported xlsx failed: %v", err)
		}
		rows, err := f.GetRows("Inventario")
		_ = f.Close()
		if err != nil {
			t.Fatalf("get rows failed: %v", err)
		}

		// Collect all cell text to assert exclusions
		var allText strings.Builder
		for _, row := range rows {
			for _, cell := range row {
				allText.WriteString(cell)
				allText.WriteByte('\n')
			}
		}
		flat := allText.String()

		for _, forbidden := range []string{
			"SECRET_ALT_VANCO",
			"SECRET_ALT_HEP_AMP",
			"SECRET_ALT_HEP_SOL",
			"SECRET_ALT_OMEP",
			"SECRET_ALT_LORA",
			"VAN-ZERO",
			"OME-0",
			"Omeprazol",
			"Loratadina",
		} {
			if strings.Contains(flat, forbidden) {
				t.Fatalf("exported Excel must NOT contain %q", forbidden)
			}
		}

		// Expect 4 distinct groups (rows start at index 4 -> row 5 in Excel):
		// 1: Heparina | Ampolla | 5000UI/ml (1.1: HEP-A1 -> 80)
		// 2: Heparina | Solución | 25000UI/5ml (2.1: HEP-S1 -> 20)
		// 3: Vancomicina | Ampolla | 1gr (3.1: VAN-900 -> 40)
		// 4: Vancomicina | Ampolla | 500mg (4.1: VAN-001 -> 100, 4.2: VAN-002 -> 50)
		// + TOTAL GENERAL row
		expected := []struct {
			num  string
			name string
			conc string
		}{
			{"1", "Heparina", "5000UI/ml"},
			{"1.1", "Lote HEP-A1", ""},
			{"2", "Heparina", "25000UI/5ml"},
			{"2.1", "Lote HEP-S1", ""},
			{"3", "Vancomicina", "1gr"},
			{"3.1", "Lote VAN-900", ""},
			{"4", "Vancomicina", "500mg"},
			{"4.1", "Lote VAN-001", ""},
			{"4.2", "Lote VAN-002", ""},
		}

		if len(rows) < 4+len(expected)+1 {
			t.Fatalf("unexpected row count %d: %+v", len(rows), rows)
		}

		for i, exp := range expected {
			got := rows[4+i]
			if len(got) < 2 || got[0] != exp.num || got[1] != exp.name {
				t.Fatalf("row %d mismatch: expected (%q, %q), got %+v", 5+i, exp.num, exp.name, got)
			}
			if exp.conc != "" && (len(got) < 4 || got[3] != exp.conc) {
				t.Fatalf("row %d concentration mismatch: expected %q, got %+v", 5+i, exp.conc, got)
			}
		}

		// Check formulas on Vancomicina 500mg parent row (row 11) and TOTAL GENERAL (row 14)
		f2, _ := excelize.OpenReader(bytes.NewReader(body))
		vanco500Formula, _ := f2.GetCellFormula("Inventario", "F11")
		if vanco500Formula != "SUM(F12:F13)" {
			t.Fatalf("expected SUM(F12:F13) on F11, got %q", vanco500Formula)
		}
		totalFormula, _ := f2.GetCellFormula("Inventario", "F14")
		if totalFormula != "F5+F7+F9+F11" {
			t.Fatalf("expected F5+F7+F9+F11 on F14, got %q", totalFormula)
		}
		// Check outline level of a child row
		level, _ := f2.GetRowOutlineLevel("Inventario", 12)
		if level != 1 {
			t.Fatalf("expected outline level 1 on child row 12, got %d", level)
		}
		_ = f2.Close()
	}
}

func jsonNum(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestDatabaseBackupAndPasswordResetRBAC(t *testing.T) {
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

	// Create asistente and personal users
	createAndLogin := func(nombre string, ci int64, cargo string) *http.Cookie {
		r, _ := doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/request", map[string]any{
			"nombre": nombre,
			"ci":     ci,
		}, nil)
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("request %s failed: %d", nombre, r.StatusCode)
		}
		r, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/requests/"+jsonNum(ci)+"/approve", map[string]any{
			"cargo": cargo,
		}, bossCookie)
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("approve %s failed: %d", nombre, r.StatusCode)
		}
		r, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{
			"ci":       ci,
			"password": "PasswordSegura1",
		}, nil)
		c := findCookie(r, env.cfg.CookieName)
		if r.StatusCode != http.StatusOK || c == nil {
			t.Fatalf("login %s failed: %d", nombre, r.StatusCode)
		}
		return c
	}

	asistenteCookie := createAndLogin("Carlos Asistente", 30000001, domain.RoleAsistente)
	personalCookie := createAndLogin("Sofia Personal", 30000002, domain.RolePersonal)

	// 1. Backup endpoint: 403 for asistente & personal, 200 with valid SQLite header for jefe_almacen
	resp, _ = doJSON(t, client, http.MethodGet, env.server.URL+"/api/backup/db", nil, asistenteCookie)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 backup for asistente, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, client, http.MethodGet, env.server.URL+"/api/backup/db", nil, personalCookie)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 backup for personal, got %d", resp.StatusCode)
	}

	resp, body := doJSON(t, client, http.MethodGet, env.server.URL+"/api/backup/db", nil, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 backup for jefe_almacen, got %d: %s", resp.StatusCode, body)
	}
	if !strings.HasPrefix(string(body), "SQLite format 3\x00") {
		t.Fatalf("backup response does not start with SQLite magic header")
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, ".db") {
		t.Fatalf("unexpected Content-Disposition for backup: %q", cd)
	}

	// 2. Password reset: 403 for asistente/personal, 200 for jefe_almacen
	resp, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/usuarios/30000002/reset-password", nil, asistenteCookie)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 reset-password for asistente, got %d", resp.StatusCode)
	}

	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/usuarios/30000002/reset-password", nil, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 reset-password for jefe_almacen, got %d: %s", resp.StatusCode, body)
	}

	// Previous personal cookie must be revoked immediately
	resp, _ = doJSON(t, client, http.MethodGet, env.server.URL+"/api/auth/me", nil, personalCookie)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked personal session after reset, got %d", resp.StatusCode)
	}

	// Login start for personal must now return needs_password_setup
	resp, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/start", map[string]any{"ci": 30000002}, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "needs_password_setup") {
		t.Fatalf("expected needs_password_setup after reset, got %d: %s", resp.StatusCode, body)
	}
}

func TestExportRegistrosExcelRBACAndPeriods(t *testing.T) {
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

	// Create personal user
	doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/request", map[string]any{"nombre": "Ana Personal", "ci": 40000001}, nil)
	doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/requests/40000001/approve", map[string]any{"cargo": domain.RolePersonal}, bossCookie)
	resp, _ = doJSON(t, client, http.MethodPost, env.server.URL+"/api/auth/login/setup-password", map[string]any{"ci": 40000001, "password": "PasswordSegura1"}, nil)
	personalCookie := findCookie(resp, env.cfg.CookieName)

	// Personal must get 403
	resp, _ = doJSON(t, client, http.MethodGet, env.server.URL+"/api/registros/export?months=1", nil, personalCookie)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for personal, got %d", resp.StatusCode)
	}

	// Seed a medicamento, lote, and two registros in different months (2026-10 and 2026-12)
	_, body := doJSON(t, client, http.MethodPost, env.server.URL+"/api/meds", map[string]any{"nombre": "Amoxicilina", "tipo": "Cápsula"}, bossCookie)
	var med domain.Medicamento
	_ = json.Unmarshal(body, &med)

	_, body = doJSON(t, client, http.MethodPost, env.server.URL+"/api/lotes", map[string]any{
		"medicamento_id": med.ID, "codigo": "AMX-01", "concentracion": "500mg", "cantidad": 0,
	}, bossCookie)
	var lote domain.Lote
	_ = json.Unmarshal(body, &lote)

	_, err := env.db.Write.Exec(`
		INSERT INTO registros (medicamento_id, usuario_id, lote_id, fecha, entrada, salida, nota) VALUES
		(?, 10000001, ?, '2026-10-15T10:00:00Z', 50, 0, 'Compra Octubre'),
		(?, 10000001, ?, '2026-12-10T14:30:00Z', 0, 12, 'Entrega Diciembre')
	`, med.ID, lote.ID, med.ID, lote.ID)
	if err != nil {
		t.Fatalf("seed registros: %v", err)
	}

	// 1. Export single month 2026-12 -> sheet "Diciembre 2026" with hierarchical parent + child row
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/registros/export?month=2026-12", nil, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export month=2026-12 failed %d: %s", resp.StatusCode, body)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "registros_farmacia_2026-12.xlsx") {
		t.Fatalf("unexpected filename: %q", cd)
	}
	f, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	rows, err := f.GetRows("Diciembre 2026")
	if err != nil {
		t.Fatalf("expected sheet 'Diciembre 2026': %v", err)
	}
	parentInFormula, _ := f.GetCellFormula("Diciembre 2026", "F5")
	parentOutFormula, _ := f.GetCellFormula("Diciembre 2026", "G5")
	childLevel, _ := f.GetRowOutlineLevel("Diciembre 2026", 6)
	_ = f.Close()

	// Row 5 (index 4): parent "1 | Amoxicilina | Cápsula | 500mg"
	// Row 6 (index 5): child "1.1 | Lote AMX-01 | ... | Entrega Diciembre"
	if len(rows) < 7 || rows[4][0] != "1" || rows[4][1] != "Amoxicilina" || rows[4][3] != "500mg" {
		t.Fatalf("unexpected parent row in Diciembre 2026: %+v", rows)
	}
	if rows[5][0] != "1.1" || rows[5][1] != "Lote AMX-01" || !strings.Contains(strings.Join(rows[5], " "), "Entrega Diciembre") {
		t.Fatalf("unexpected child row in Diciembre 2026: %+v", rows[5])
	}
	if parentInFormula != "SUM(F6:F6)" || parentOutFormula != "SUM(G6:G6)" {
		t.Fatalf("unexpected parent formulas: in=%q out=%q", parentInFormula, parentOutFormula)
	}
	if childLevel != 1 {
		t.Fatalf("expected outline level 1 on child row 6, got %d", childLevel)
	}

	// 2. Export range 2026-10 to 2026-12 -> 3 separate month tabs ("Octubre 2026", "Noviembre 2026", "Diciembre 2026")
	resp, body = doJSON(t, client, http.MethodGet, env.server.URL+"/api/registros/export?from=2026-10&to=2026-12", nil, bossCookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export range failed %d: %s", resp.StatusCode, body)
	}
	f2, _ := excelize.OpenReader(bytes.NewReader(body))
	sheets := f2.GetSheetList()
	octRows, _ := f2.GetRows("Octubre 2026")
	decRows, _ := f2.GetRows("Diciembre 2026")
	_ = f2.Close()

	if len(sheets) != 3 || sheets[0] != "Octubre 2026" || sheets[1] != "Noviembre 2026" || sheets[2] != "Diciembre 2026" {
		t.Fatalf("expected 3 month tabs, got %+v", sheets)
	}
	if !strings.Contains(strings.Join(octRows[5], " "), "Compra Octubre") {
		t.Fatalf("expected Compra Octubre in Octubre 2026 tab, got %+v", octRows)
	}
	if !strings.Contains(strings.Join(decRows[5], " "), "Entrega Diciembre") {
		t.Fatalf("expected Entrega Diciembre in Diciembre 2026 tab, got %+v", decRows)
	}

	// 3. Invalid range (to < from) must return 400
	resp, _ = doJSON(t, client, http.MethodGet, env.server.URL+"/api/registros/export?from=2026-12&to=2026-10", nil, bossCookie)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for reversed range, got %d", resp.StatusCode)
	}
}
