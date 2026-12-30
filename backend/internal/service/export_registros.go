package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"farmacia-inventario/backend/internal/domain"
)

const maxExportMonths = 24

// RegistrosExportParams selects which calendar month(s) to export.
// Supported modes:
//   - Month ("YYYY-MM"): a single specific month
//   - From ("YYYY-MM") + To ("YYYY-MM"): inclusive month range
//   - Months (1..24): last N calendar months including the current month (default 1)
type RegistrosExportParams struct {
	Month  string
	Months int
	From   string
	To     string
}

type resolvedPeriod struct {
	startTime   time.Time
	endExclTime time.Time
	monthList   []time.Time
	label       string
	fileSlug    string
}

// BuildRegistrosExcel generates an .xlsx workbook with one worksheet tab per month,
// where each tab groups movements hierarchically by (medicamento, tipo, concentración)
// with per-lote movement sub-rows (1, 1.1, 1.2...) showing date, note, and quantities.
func (s *ExportService) BuildRegistrosExcel(ctx context.Context, actor domain.Usuario, params RegistrosExportParams) (string, []byte, error) {
	if !domain.IsManagerRole(actor.Cargo) {
		return "", nil, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "Solo el jefe de almacén o asistente pueden exportar los registros.")
	}

	now := s.nowFn()
	period, err := resolveRegistrosPeriod(params, now)
	if err != nil {
		return "", nil, err
	}

	startISO := period.startTime.UTC().Format(time.RFC3339)
	endISO := period.endExclTime.UTC().Format(time.RFC3339)

	rows, err := s.regRepo.ListByDateRange(ctx, s.db.Read, startISO, endISO)
	if err != nil {
		return "", nil, err
	}

	data, err := renderRegistrosWorkbook(rows, period, actor, now)
	if err != nil {
		return "", nil, fmt.Errorf("render registros excel: %w", err)
	}

	filename := fmt.Sprintf("registros_farmacia_%s.xlsx", period.fileSlug)
	return filename, data, nil
}

func enumerateMonths(start, endExcl time.Time) []time.Time {
	list := make([]time.Time, 0)
	for cur := start; cur.Before(endExcl); cur = cur.AddDate(0, 1, 0) {
		list = append(list, cur)
	}
	return list
}

func resolveRegistrosPeriod(params RegistrosExportParams, now time.Time) (resolvedPeriod, error) {
	monthStr := strings.TrimSpace(params.Month)
	fromStr := strings.TrimSpace(params.From)
	toStr := strings.TrimSpace(params.To)

	if monthStr != "" {
		t, err := time.Parse("2006-01", monthStr)
		if err != nil {
			return resolvedPeriod{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_MONTH", "Formato de mes inválido (usa YYYY-MM).")
		}
		start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		endExcl := start.AddDate(0, 1, 0)
		return resolvedPeriod{
			startTime:   start,
			endExclTime: endExcl,
			monthList:   enumerateMonths(start, endExcl),
			label:       formatSpanishMonth(start),
			fileSlug:    start.Format("2006-01"),
		}, nil
	}

	if fromStr != "" || toStr != "" {
		if fromStr == "" || toStr == "" {
			return resolvedPeriod{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_RANGE", "Debes indicar tanto el mes inicial (from) como el mes final (to).")
		}
		tFrom, err := time.Parse("2006-01", fromStr)
		if err != nil {
			return resolvedPeriod{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_RANGE", "Formato de mes inicial inválido (usa YYYY-MM).")
		}
		tTo, err := time.Parse("2006-01", toStr)
		if err != nil {
			return resolvedPeriod{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_RANGE", "Formato de mes final inválido (usa YYYY-MM).")
		}
		start := time.Date(tFrom.Year(), tFrom.Month(), 1, 0, 0, 0, 0, time.UTC)
		endMonth := time.Date(tTo.Year(), tTo.Month(), 1, 0, 0, 0, 0, time.UTC)
		if endMonth.Before(start) {
			return resolvedPeriod{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_RANGE", "El mes final no puede ser anterior al mes inicial.")
		}
		monthsSpan := (endMonth.Year()-start.Year())*12 + int(endMonth.Month()-start.Month()) + 1
		if monthsSpan > maxExportMonths {
			return resolvedPeriod{}, domain.NewAppError(domain.ErrInvalidInput, "RANGE_TOO_LARGE", fmt.Sprintf("El rango máximo permitido es de %d meses.", maxExportMonths))
		}
		endExcl := endMonth.AddDate(0, 1, 0)
		if start.Equal(endMonth) {
			return resolvedPeriod{
				startTime:   start,
				endExclTime: endExcl,
				monthList:   enumerateMonths(start, endExcl),
				label:       formatSpanishMonth(start),
				fileSlug:    start.Format("2006-01"),
			}, nil
		}
		return resolvedPeriod{
			startTime:   start,
			endExclTime: endExcl,
			monthList:   enumerateMonths(start, endExcl),
			label:       fmt.Sprintf("%s a %s", formatSpanishMonth(start), formatSpanishMonth(endMonth)),
			fileSlug:    fmt.Sprintf("%s_a_%s", start.Format("2006-01"), endMonth.Format("2006-01")),
		}, nil
	}

	months := params.Months
	if months == 0 {
		months = 1
	}
	if months < 1 || months > maxExportMonths {
		return resolvedPeriod{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_MONTHS", fmt.Sprintf("La cantidad de meses debe estar entre 1 y %d.", maxExportMonths))
	}

	currentMonth := time.Date(now.UTC().Year(), now.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	start := currentMonth.AddDate(0, -(months - 1), 0)
	endExcl := currentMonth.AddDate(0, 1, 0)

	if months == 1 {
		return resolvedPeriod{
			startTime:   start,
			endExclTime: endExcl,
			monthList:   enumerateMonths(start, endExcl),
			label:       formatSpanishMonth(start),
			fileSlug:    start.Format("2006-01"),
		}, nil
	}
	return resolvedPeriod{
		startTime:   start,
		endExclTime: endExcl,
		monthList:   enumerateMonths(start, endExcl),
		label:       fmt.Sprintf("Últimos %d meses (%s a %s)", months, formatSpanishMonth(start), formatSpanishMonth(currentMonth)),
		fileSlug:    fmt.Sprintf("%s_a_%s", start.Format("2006-01"), currentMonth.Format("2006-01")),
	}, nil
}

func formatSpanishMonth(t time.Time) string {
	names := [...]string{
		"", "Enero", "Febrero", "Marzo", "Abril", "Mayo", "Junio",
		"Julio", "Agosto", "Septiembre", "Octubre", "Noviembre", "Diciembre",
	}
	return fmt.Sprintf("%s %d", names[t.Month()], t.Year())
}

type registroMedGroup struct {
	nombre        string
	tipo          string
	concentracion string
	sortKey       string
	movimientos   []domain.Registro
	totalEntradas int
	totalSalidas  int
}

func groupRegistrosByMed(rows []domain.Registro) []registroMedGroup {
	indexByKey := make(map[string]int)
	groups := make([]registroMedGroup, 0)

	for _, reg := range rows {
		nombre := strings.TrimSpace(reg.MedicamentoNombre)
		tipo := strings.TrimSpace(reg.Tipo)
		conc := ""
		if reg.Concentracion != nil {
			conc = strings.TrimSpace(*reg.Concentracion)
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
			groups = append(groups, registroMedGroup{
				nombre:        nombre,
				tipo:          tipo,
				concentracion: displayConc,
				sortKey:       key,
			})
		}
		groups[idx].movimientos = append(groups[idx].movimientos, reg)
		groups[idx].totalEntradas += reg.Entrada
		groups[idx].totalSalidas += reg.Salida
	}

	sort.Slice(groups, func(i, j int) bool {
		return groups[i].sortKey < groups[j].sortKey
	})
	return groups
}

type registroStyles struct {
	title        int
	meta         int
	header       int
	parentText   int
	parentCenter int
	parentIn     int
	parentOut    int
	childCode    int
	childText    int
	childCenter  int
	childIn      int
	childOut     int
	childZero    int
	childNote    int
	totalLabel   int
	totalNum     int
	empty        int
}

func createRegistroStyles(f *excelize.File) registroStyles {
	thinBorder := []excelize.Border{
		{Type: "left", Color: "D1D5DB", Style: 1},
		{Type: "right", Color: "D1D5DB", Style: 1},
		{Type: "top", Color: "D1D5DB", Style: 1},
		{Type: "bottom", Color: "D1D5DB", Style: 1},
	}
	totalBorder := []excelize.Border{
		{Type: "left", Color: "9CA3AF", Style: 1},
		{Type: "right", Color: "9CA3AF", Style: 1},
		{Type: "top", Color: "1F2937", Style: 2},
		{Type: "bottom", Color: "1F2937", Style: 2},
	}

	mk := func(s *excelize.Style) int {
		id, _ := f.NewStyle(s)
		return id
	}

	return registroStyles{
		title: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 14, Color: "FFFFFF"},
			Fill:      excelize.Fill{Type: "pattern", Color: []string{"1976D2"}, Pattern: 1},
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		}),
		meta: mk(&excelize.Style{
			Font:      &excelize.Font{Size: 9.5, Color: "374151"},
			Fill:      excelize.Fill{Type: "pattern", Color: []string{"F3F4F6"}, Pattern: 1},
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
			Border:    thinBorder,
		}),
		header: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 10, Color: "FFFFFF"},
			Fill:      excelize.Fill{Type: "pattern", Color: []string{"1565C0"}, Pattern: 1},
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
			Border:    thinBorder,
		}),
		parentText: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 10, Color: "111827"},
			Fill:      excelize.Fill{Type: "pattern", Color: []string{"E3F2FD"}, Pattern: 1},
			Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"},
			Border:    thinBorder,
		}),
		parentCenter: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 10, Color: "111827"},
			Fill:      excelize.Fill{Type: "pattern", Color: []string{"E3F2FD"}, Pattern: 1},
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
			Border:    thinBorder,
		}),
		parentIn: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 10, Color: "15803D"},
			Fill:      excelize.Fill{Type: "pattern", Color: []string{"E3F2FD"}, Pattern: 1},
			Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
			NumFmt:    3,
			Border:    thinBorder,
		}),
		parentOut: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 10, Color: "B91C1C"},
			Fill:      excelize.Fill{Type: "pattern", Color: []string{"E3F2FD"}, Pattern: 1},
			Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
			NumFmt:    3,
			Border:    thinBorder,
		}),
		childCode: mk(&excelize.Style{
			Font:      &excelize.Font{Size: 9.5, Color: "4B5563"},
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
			Border:    thinBorder,
		}),
		childText: mk(&excelize.Style{
			Font:      &excelize.Font{Size: 9.5, Color: "1F2937"},
			Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", Indent: 2},
			Border:    thinBorder,
		}),
		childCenter: mk(&excelize.Style{
			Font:      &excelize.Font{Size: 9.5, Color: "374151"},
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
			Border:    thinBorder,
		}),
		childIn: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 9.5, Color: "15803D"},
			Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
			NumFmt:    3,
			Border:    thinBorder,
		}),
		childOut: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 9.5, Color: "B91C1C"},
			Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
			NumFmt:    3,
			Border:    thinBorder,
		}),
		childZero: mk(&excelize.Style{
			Font:      &excelize.Font{Size: 9.5, Color: "9CA3AF"},
			Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
			NumFmt:    3,
			Border:    thinBorder,
		}),
		childNote: mk(&excelize.Style{
			Font:      &excelize.Font{Size: 9.5, Color: "1F2937"},
			Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", WrapText: true},
			Border:    thinBorder,
		}),
		totalLabel: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 10.5, Color: "111827"},
			Fill:      excelize.Fill{Type: "pattern", Color: []string{"E5E7EB"}, Pattern: 1},
			Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
			Border:    totalBorder,
		}),
		totalNum: mk(&excelize.Style{
			Font:      &excelize.Font{Bold: true, Size: 10.5, Color: "111827"},
			Fill:      excelize.Fill{Type: "pattern", Color: []string{"E5E7EB"}, Pattern: 1},
			Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
			NumFmt:    3,
			Border:    totalBorder,
		}),
		empty: mk(&excelize.Style{
			Font:      &excelize.Font{Italic: true, Size: 10, Color: "6B7280"},
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
			Border:    thinBorder,
		}),
	}
}

func renderRegistrosWorkbook(rows []domain.Registro, period resolvedPeriod, actor domain.Usuario, now time.Time) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	styles := createRegistroStyles(f)

	// Partition rows by YYYY-MM bucket
	byMonth := make(map[string][]domain.Registro, len(period.monthList))
	for _, reg := range rows {
		key := extractYearMonth(reg.Fecha)
		byMonth[key] = append(byMonth[key], reg)
	}

	for idx, monthTime := range period.monthList {
		sheetName := formatSpanishMonth(monthTime)
		if idx == 0 {
			if err := f.SetSheetName("Sheet1", sheetName); err != nil {
				return nil, err
			}
		} else {
			if _, err := f.NewSheet(sheetName); err != nil {
				return nil, err
			}
		}

		monthKey := monthTime.Format("2006-01")
		renderMonthlySheet(f, sheetName, byMonth[monthKey], actor, now, styles)
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func renderMonthlySheet(
	f *excelize.File,
	sheet string,
	monthRows []domain.Registro,
	actor domain.Usuario,
	now time.Time,
	st registroStyles,
) {
	groups := groupRegistrosByMed(monthRows)

	// Banner rows (A..I)
	_ = f.MergeCell(sheet, "A1", "I1")
	_ = f.SetCellValue(sheet, "A1", fmt.Sprintf("MOVIMIENTOS DE FARMACIA HLO — %s", strings.ToUpper(sheet)))
	_ = f.SetCellStyle(sheet, "A1", "I1", st.title)
	_ = f.SetRowHeight(sheet, 1, 28)

	_ = f.MergeCell(sheet, "A2", "I2")
	_ = f.SetCellValue(sheet, "A2", fmt.Sprintf(
		"Mes: %s  |  Generado el: %s  |  Responsable: %s (%s)  |  Medicamentos: %d  |  Movimientos: %d",
		sheet,
		now.Format("02/01/2006 15:04"),
		actor.Nombre,
		formatRoleLabel(actor.Cargo),
		len(groups),
		len(monthRows),
	))
	_ = f.SetCellStyle(sheet, "A2", "I2", st.meta)
	_ = f.SetRowHeight(sheet, 2, 20)
	_ = f.SetRowHeight(sheet, 3, 8)

	headers := []string{"Nº", "Medicamento / Lote", "Tipo", "Concentración", "Fecha y hora", "Entradas", "Salidas", "Responsable", "Nota"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 4)
		_ = f.SetCellValue(sheet, cell, h)
	}
	_ = f.SetCellStyle(sheet, "A4", "I4", st.header)
	_ = f.SetRowHeight(sheet, 4, 24)

	rowIdx := 5
	parentInRefs := make([]string, 0, len(groups))
	parentOutRefs := make([]string, 0, len(groups))

	if len(groups) == 0 {
		_ = f.MergeCell(sheet, "A5", "I5")
		_ = f.SetCellValue(sheet, "A5", "No se registraron movimientos en este mes.")
		_ = f.SetCellStyle(sheet, "A5", "I5", st.empty)
		_ = f.SetRowHeight(sheet, 5, 24)
		rowIdx = 6
	} else {
		for gIdx, group := range groups {
			parentRow := rowIdx
			groupNum := gIdx + 1
			firstChild := parentRow + 1
			lastChild := parentRow + len(group.movimientos)

			_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", parentRow), groupNum)
			_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", parentRow), group.nombre)
			_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", parentRow), group.tipo)
			_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", parentRow), group.concentracion)
			_ = f.SetCellValue(sheet, fmt.Sprintf("E%d", parentRow), "—")
			_ = f.SetCellFormula(sheet, fmt.Sprintf("F%d", parentRow), fmt.Sprintf("SUM(F%d:F%d)", firstChild, lastChild))
			_ = f.SetCellFormula(sheet, fmt.Sprintf("G%d", parentRow), fmt.Sprintf("SUM(G%d:G%d)", firstChild, lastChild))
			_ = f.SetCellValue(sheet, fmt.Sprintf("H%d", parentRow), "—")
			_ = f.SetCellValue(sheet, fmt.Sprintf("I%d", parentRow), "—")

			_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", parentRow), fmt.Sprintf("A%d", parentRow), st.parentCenter)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", parentRow), fmt.Sprintf("B%d", parentRow), st.parentText)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("C%d", parentRow), fmt.Sprintf("E%d", parentRow), st.parentCenter)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("F%d", parentRow), fmt.Sprintf("F%d", parentRow), st.parentIn)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("G%d", parentRow), fmt.Sprintf("G%d", parentRow), st.parentOut)
			_ = f.SetCellStyle(sheet, fmt.Sprintf("H%d", parentRow), fmt.Sprintf("I%d", parentRow), st.parentCenter)
			_ = f.SetRowHeight(sheet, parentRow, 22)

			parentInRefs = append(parentInRefs, fmt.Sprintf("F%d", parentRow))
			parentOutRefs = append(parentOutRefs, fmt.Sprintf("G%d", parentRow))
			rowIdx++

			for mIdx, mov := range group.movimientos {
				childRow := rowIdx
				_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", childRow), fmt.Sprintf("%d.%d", groupNum, mIdx+1))
				_ = f.SetCellValue(sheet, fmt.Sprintf("B%d", childRow), fmt.Sprintf("Lote %s", mov.CodigoLote))
				_ = f.SetCellValue(sheet, fmt.Sprintf("C%d", childRow), "")
				_ = f.SetCellValue(sheet, fmt.Sprintf("D%d", childRow), "")
				_ = f.SetCellValue(sheet, fmt.Sprintf("E%d", childRow), formatExportDateTime(mov.Fecha))
				_ = f.SetCellValue(sheet, fmt.Sprintf("F%d", childRow), mov.Entrada)
				_ = f.SetCellValue(sheet, fmt.Sprintf("G%d", childRow), mov.Salida)
				_ = f.SetCellValue(sheet, fmt.Sprintf("H%d", childRow), mov.NombreUsuario)
				_ = f.SetCellValue(sheet, fmt.Sprintf("I%d", childRow), mov.Nota)

				_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", childRow), fmt.Sprintf("A%d", childRow), st.childCode)
				_ = f.SetCellStyle(sheet, fmt.Sprintf("B%d", childRow), fmt.Sprintf("B%d", childRow), st.childText)
				_ = f.SetCellStyle(sheet, fmt.Sprintf("C%d", childRow), fmt.Sprintf("E%d", childRow), st.childCenter)
				if mov.Entrada > 0 {
					_ = f.SetCellStyle(sheet, fmt.Sprintf("F%d", childRow), fmt.Sprintf("F%d", childRow), st.childIn)
				} else {
					_ = f.SetCellStyle(sheet, fmt.Sprintf("F%d", childRow), fmt.Sprintf("F%d", childRow), st.childZero)
				}
				if mov.Salida > 0 {
					_ = f.SetCellStyle(sheet, fmt.Sprintf("G%d", childRow), fmt.Sprintf("G%d", childRow), st.childOut)
				} else {
					_ = f.SetCellStyle(sheet, fmt.Sprintf("G%d", childRow), fmt.Sprintf("G%d", childRow), st.childZero)
				}
				_ = f.SetCellStyle(sheet, fmt.Sprintf("H%d", childRow), fmt.Sprintf("I%d", childRow), st.childNote)
				_ = f.SetRowOutlineLevel(sheet, childRow, 1)
				_ = f.SetRowHeight(sheet, childRow, 20)
				rowIdx++
			}
		}
	}

	// Totals row summing only parent rows
	_ = f.MergeCell(sheet, fmt.Sprintf("A%d", rowIdx), fmt.Sprintf("E%d", rowIdx))
	_ = f.SetCellValue(sheet, fmt.Sprintf("A%d", rowIdx), "TOTALES DEL MES")
	if len(parentInRefs) > 0 {
		_ = f.SetCellFormula(sheet, fmt.Sprintf("F%d", rowIdx), strings.Join(parentInRefs, "+"))
		_ = f.SetCellFormula(sheet, fmt.Sprintf("G%d", rowIdx), strings.Join(parentOutRefs, "+"))
	} else {
		_ = f.SetCellValue(sheet, fmt.Sprintf("F%d", rowIdx), 0)
		_ = f.SetCellValue(sheet, fmt.Sprintf("G%d", rowIdx), 0)
	}
	_ = f.MergeCell(sheet, fmt.Sprintf("H%d", rowIdx), fmt.Sprintf("I%d", rowIdx))
	_ = f.SetCellStyle(sheet, fmt.Sprintf("A%d", rowIdx), fmt.Sprintf("E%d", rowIdx), st.totalLabel)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("F%d", rowIdx), fmt.Sprintf("G%d", rowIdx), st.totalNum)
	_ = f.SetCellStyle(sheet, fmt.Sprintf("H%d", rowIdx), fmt.Sprintf("I%d", rowIdx), st.totalLabel)
	_ = f.SetRowHeight(sheet, rowIdx, 24)

	widths := map[string]float64{
		"A": 9, "B": 30, "C": 14, "D": 16, "E": 18, "F": 12, "G": 12, "H": 22, "I": 34,
	}
	for col, w := range widths {
		_ = f.SetColWidth(sheet, col, col, w)
	}
	configurePrintAndFreeze(f, sheet)
}

func configurePrintAndFreeze(f *excelize.File, sheet string) {
	_ = f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		YSplit:      4,
		TopLeftCell: "A5",
		ActivePane:  "bottomLeft",
	})
	fitToPage := true
	summaryBelow := false
	orientation := "landscape"
	fitWidth := 1
	fitHeight := 0
	_ = f.SetSheetProps(sheet, &excelize.SheetPropsOptions{
		FitToPage:           &fitToPage,
		OutlineSummaryBelow: &summaryBelow,
	})
	_ = f.SetPageLayout(sheet, &excelize.PageLayoutOptions{
		Orientation: &orientation,
		FitToWidth:  &fitWidth,
		FitToHeight: &fitHeight,
	})
}

func extractYearMonth(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 7 {
		return trimmed[:7]
	}
	return trimmed
}

func formatExportDateTime(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return t.Local().Format("02/01/2006 15:04")
	}
	if len(trimmed) >= 10 {
		if t, err := time.Parse("2006-01-02", trimmed[:10]); err == nil {
			return t.Format("02/01/2006")
		}
	}
	return trimmed
}
