package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
	"farmacia-inventario/backend/internal/repository"
)

type ExportService struct {
	db       *db.DB
	loteRepo *repository.LoteRepository
	regRepo  *repository.RegistroRepository
	nowFn    func() time.Time
}

func NewExportService(database *db.DB, loteRepo *repository.LoteRepository, regRepo *repository.RegistroRepository) *ExportService {
	return &ExportService{
		db:       database,
		loteRepo: loteRepo,
		regRepo:  regRepo,
		nowFn:    func() time.Time { return time.Now() },
	}
}

type inventoryGroup struct {
	nombre        string
	tipo          string
	concentracion string
	sortKey       string
	lotes         []domain.InventoryExportRow
	totalCantidad int
}

// BuildInventoryExcel generates an .xlsx backup grouped by (nombre, tipo, concentracion),
// excluding zero-stock lotes and alt_nombre. Restricted to jefe_almacen and asistente.
func (s *ExportService) BuildInventoryExcel(ctx context.Context, actor domain.Usuario) (string, []byte, error) {
	if !domain.IsManagerRole(actor.Cargo) {
		return "", nil, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "Solo el jefe de almacén o asistente pueden exportar el inventario.")
	}

	rows, err := s.loteRepo.ListInventorySnapshot(ctx, s.db.Read)
	if err != nil {
		return "", nil, err
	}

	groups, totalGeneral := groupInventoryRows(rows)
	now := s.nowFn()
	filename := fmt.Sprintf("inventario_farmacia_%s.xlsx", now.Format("2006-01-02"))

	data, err := renderInventoryWorkbook(groups, totalGeneral, actor, now)
	if err != nil {
		return "", nil, fmt.Errorf("render inventory excel: %w", err)
	}
	return filename, data, nil
}

// BuildDatabaseBackup creates a consistent online SQLite snapshot via VACUUM INTO.
// Restricted strictly to jefe_almacen.
func (s *ExportService) BuildDatabaseBackup(ctx context.Context, actor domain.Usuario) (string, []byte, error) {
	if actor.Cargo != domain.RoleJefeAlmacen {
		return "", nil, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "Solo el jefe de almacén puede descargar el respaldo de la base de datos.")
	}

	tmpDir, err := os.MkdirTemp("", "farmacia-backup-*")
	if err != nil {
		return "", nil, fmt.Errorf("create temp backup dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	tmpFile := filepath.Join(tmpDir, "backup.db")
	if _, err := s.db.Write.ExecContext(ctx, "VACUUM INTO ?", tmpFile); err != nil {
		return "", nil, fmt.Errorf("vacuum into backup file: %w", err)
	}

	data, err := os.ReadFile(tmpFile)
	if err != nil {
		return "", nil, fmt.Errorf("read backup file: %w", err)
	}

	filename := fmt.Sprintf("farmacia_backup_%s.db", s.nowFn().Format("2006-01-02"))
	return filename, data, nil
}

func groupInventoryRows(rows []domain.InventoryExportRow) ([]inventoryGroup, int) {
	indexByKey := make(map[string]int)
	groups := make([]inventoryGroup, 0)
	totalGeneral := 0

	for _, row := range rows {
		if row.Cantidad <= 0 {
			continue
		}
		nombre := strings.TrimSpace(row.MedicamentoNombre)
		tipo := strings.TrimSpace(row.MedicamentoTipo)
		conc := ""
		if row.Concentracion != nil {
			conc = strings.TrimSpace(*row.Concentracion)
		}

		key := strings.ToLower(nombre) + "\x00" + strings.ToLower(tipo) + "\x00" + strings.ToLower(conc)
		idx, exists := indexByKey[key]
		if !exists {
			displayConc := conc
			if displayConc == "" {
				displayConc = "—"
			}
			idx = len(groups)
			indexByKey[key] = idx
			groups = append(groups, inventoryGroup{
				nombre:        nombre,
				tipo:          tipo,
				concentracion: displayConc,
				sortKey:       key,
			})
		}
		groups[idx].lotes = append(groups[idx].lotes, row)
		groups[idx].totalCantidad += row.Cantidad
		totalGeneral += row.Cantidad
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].sortKey < groups[j].sortKey
	})

	return groups, totalGeneral
}

func renderInventoryWorkbook(groups []inventoryGroup, totalGeneral int, actor domain.Usuario, now time.Time) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	const sheet = "Inventario"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}

	thinBorder := []excelize.Border{
		{Type: "left", Color: "D1D5DB", Style: 1},
		{Type: "right", Color: "D1D5DB", Style: 1},
		{Type: "top", Color: "D1D5DB", Style: 1},
		{Type: "bottom", Color: "D1D5DB", Style: 1},
	}

	titleStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 14, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"1976D2"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	if err != nil {
		return nil, err
	}

	metaStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9.5, Color: "374151"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"F3F4F6"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorder,
	})
	if err != nil {
		return nil, err
	}

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10.5, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"1565C0"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border:    thinBorder,
	})
	if err != nil {
		return nil, err
	}

	parentTextStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "111827"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E3F2FD"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
		Border:    thinBorder,
	})
	if err != nil {
		return nil, err
	}

	parentCenterStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "111827"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E3F2FD"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorder,
	})
	if err != nil {
		return nil, err
	}

	parentNumStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 10, Color: "0D47A1"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E3F2FD"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		NumFmt:    3, // #,##0
		Border:    thinBorder,
	})
	if err != nil {
		return nil, err
	}

	childCodeStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9.5, Color: "4B5563"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorder,
	})
	if err != nil {
		return nil, err
	}

	childTextStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9.5, Color: "1F2937"},
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 2},
		Border:    thinBorder,
	})
	if err != nil {
		return nil, err
	}

	childCenterStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9.5, Color: "374151"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorder,
	})
	if err != nil {
		return nil, err
	}

	childNumStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 9.5, Color: "111827"},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		NumFmt:    3,
		Border:    thinBorder,
	})
	if err != nil {
		return nil, err
	}

	totalBorder := []excelize.Border{
		{Type: "left", Color: "9CA3AF", Style: 1},
		{Type: "right", Color: "9CA3AF", Style: 1},
		{Type: "top", Color: "1F2937", Style: 2},
		{Type: "bottom", Color: "1F2937", Style: 2},
	}

	totalLabelStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 11, Color: "111827"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E5E7EB"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:    totalBorder,
	})
	if err != nil {
		return nil, err
	}

	totalNumStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 11, Color: "111827"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E5E7EB"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		NumFmt:    3,
		Border:    totalBorder,
	})
	if err != nil {
		return nil, err
	}

	emptyStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Italic: true, Size: 10, Color: "6B7280"},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorder,
	})
	if err != nil {
		return nil, err
	}

	// Title and metadata banner
	_ = f.MergeCell(sheet, "A1", "F1")
	_ = f.SetCellValue(sheet, "A1", "INVENTARIO DE ALMACÉN DE FARMACIA HLO")
	_ = f.SetCellStyle(sheet, "A1", "F1", titleStyle)
	_ = f.SetRowHeight(sheet, 1, 28)

	_ = f.MergeCell(sheet, "A2", "F2")
	meta := fmt.Sprintf(
		"Generado el: %s  |  Responsable: %s (%s)  |  Grupos: %d  |  Total unidades: %d",
		now.Format("02/01/2006 15:04"),
		actor.Nombre,
		formatRoleLabel(actor.Cargo),
		len(groups),
		totalGeneral,
	)
	_ = f.SetCellValue(sheet, "A2", meta)
	_ = f.SetCellStyle(sheet, "A2", "F2", metaStyle)
	_ = f.SetRowHeight(sheet, 2, 20)

	_ = f.SetRowHeight(sheet, 3, 8)

	// Table headers (row 4)
	headers := []string{"Nº", "Medicamento / Lote", "Tipo", "Concentración", "Fecha de vencimiento", "Cantidad"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 4)
		_ = f.SetCellValue(sheet, cell, h)
	}
	_ = f.SetCellStyle(sheet, "A4", "F4", headerStyle)
	_ = f.SetRowHeight(sheet, 4, 24)

	rowIdx := 5
	parentRefs := make([]string, 0, len(groups))

	if len(groups) == 0 {
		_ = f.MergeCell(sheet, fmt.Sprintf("A%d", rowIdx), fmt.Sprintf("F%d", rowIdx))
		_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", rowIdx), "No hay lotes con stock disponible para exportar.")
		_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", rowIdx), fmt.Sprintf("F%d", rowIdx), emptyStyle)
		_ = f.SetRowHeight(sheet, rowIdx, 24)
		rowIdx++
	} else {
		for gIdx, group := range groups {
			parentRow := rowIdx
			groupNum := gIdx + 1
			firstChildRow := parentRow + 1
			lastChildRow := parentRow + len(group.lotes)

			_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", parentRow), groupNum)
			_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", parentRow), group.nombre)
			_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", parentRow), group.tipo)
			_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", parentRow), group.concentracion)
			_ = f.SetCellValue(sheet, fmt.Sprintf("E%d", parentRow), "—")
			_ = f.SetCellFormula(sheet, fmt.Sprintf("F%d", parentRow), fmt.Sprintf("SUM(F%d:F%d)", firstChildRow, lastChildRow))

			_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", parentRow), fmt.Sprintf("A%d", parentRow), parentCenterStyle)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", parentRow), fmt.Sprintf("B%d", parentRow), parentTextStyle)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("C%d", parentRow), fmt.Sprintf("E%d", parentRow), parentCenterStyle)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("F%d", parentRow), fmt.Sprintf("F%d", parentRow), parentNumStyle)
			_ = f.SetRowHeight(sheet, parentRow, 22)

			parentRefs = append(parentRefs, fmt.Sprintf("F%d", parentRow))
			rowIdx++

			for lIdx, lote := range group.lotes {
				childRow := rowIdx
				_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", childRow), fmt.Sprintf("%d.%d", groupNum, lIdx+1))
				_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", childRow), fmt.Sprintf("Lote %s", lote.LoteCodigo))
				_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", childRow), "")
				_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", childRow), "")
				_ = f.SetCellValue(sheet, fmt.Sprintf("E%d", childRow), formatExportDate(lote.Vencimiento))
				_ = f.SetCellValue(sheet, fmt.Sprintf("F%d", childRow), lote.Cantidad)

				_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", childRow), fmt.Sprintf("A%d", childRow), childCodeStyle)
				_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", childRow), fmt.Sprintf("B%d", childRow), childTextStyle)
				_ = f.SetCellStyle(sheet, fmt.Sprintf("C%d", childRow), fmt.Sprintf("E%d", childRow), childCenterStyle)
				_ = f.SetCellStyle(sheet, fmt.Sprintf("F%d", childRow), fmt.Sprintf("F%d", childRow), childNumStyle)
				_ = f.SetRowOutlineLevel(sheet, childRow, 1)
				_ = f.SetRowHeight(sheet, childRow, 19)
				rowIdx++
			}
		}
	}

	// Grand total row summing only parent rows
	_ = f.MergeCell(sheet, fmt.Sprintf("A%d", rowIdx), fmt.Sprintf("E%d", rowIdx))
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", rowIdx), "TOTAL GENERAL")
	if len(parentRefs) > 0 {
		_ = f.SetCellFormula(sheet, fmt.Sprintf("F%d", rowIdx), strings.Join(parentRefs, "+"))
	} else {
		_ = f.SetCellValue(sheet, fmt.Sprintf("F%d", rowIdx), 0)
	}
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", rowIdx), fmt.Sprintf("E%d", rowIdx), totalLabelStyle)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("F%d", rowIdx), fmt.Sprintf("F%d", rowIdx), totalNumStyle)
	_ = f.SetRowHeight(sheet, rowIdx, 24)

	// Column widths
	colWidths := map[string]float64{
		"A": 9,
		"B": 36,
		"C": 16,
		"D": 18,
		"E": 22,
		"F": 14,
	}
	for col, width := range colWidths {
		_ = f.SetColWidth(sheet, col, col, width)
	}

	// Freeze header rows and configure landscape printing
	_ = f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		YSplit:      4,
		TopLeftCell: "A5",
		ActivePane:  "bottomLeft",
	})

	fitToPage := true
	orientation := "landscape"
	fitWidth := 1
	fitHeight := 0
	summaryBelow := false
	_ = f.SetSheetProps(sheet, &excelize.SheetPropsOptions{
		FitToPage:           &fitToPage,
		OutlineSummaryBelow: &summaryBelow,
	})
	_ = f.SetPageLayout(sheet, &excelize.PageLayoutOptions{
		Orientation: &orientation,
		FitToWidth:  &fitWidth,
		FitToHeight: &fitHeight,
	})

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func formatExportDate(raw *string) string {
	if raw == nil {
		return "Sin fecha"
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return "Sin fecha"
	}
	if len(trimmed) >= 10 {
		trimmed = trimmed[:10]
	}
	if t, err := time.Parse("2006-01-02", trimmed); err == nil {
		return t.Format("02/01/2006")
	}
	return trimmed
}

func formatRoleLabel(cargo string) string {
	switch cargo {
	case domain.RoleJefeAlmacen:
		return "Jefe de almacén"
	case domain.RoleAsistente:
		return "Asistente"
	default:
		return cargo
	}
}
