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
