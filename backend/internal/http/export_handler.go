package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"farmacia-inventario/backend/internal/domain"
	"farmacia-inventario/backend/internal/service"
)

type ExportHandler struct {
	svc *service.ExportService
}

func NewExportHandler(svc *service.ExportService) *ExportHandler {
	return &ExportHandler{svc: svc}
}

func (h *ExportHandler) ExportInventory(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	filename, data, err := h.svc.BuildInventoryExcel(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *ExportHandler) ExportDatabaseBackup(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	filename, data, err := h.svc.BuildDatabaseBackup(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *ExportHandler) ExportRegistros(w http.ResponseWriter, r *http.Request) {
	actor, _ := userFromContext(r.Context())
	q := r.URL.Query()

	var months int
	if rawMonths := q.Get("months"); rawMonths != "" {
		parsed, err := strconv.Atoi(rawMonths)
		if err != nil {
			writeError(w, domain.NewAppError(domain.ErrInvalidInput, "INVALID_MONTHS", "El parámetro months debe ser un número entero."))
			return
		}
		months = parsed
	}

	filename, data, err := h.svc.BuildRegistrosExcel(r.Context(), actor, service.RegistrosExportParams{
		Month:  q.Get("month"),
		Months: months,
		From:   q.Get("from"),
		To:     q.Get("to"),
	})
	if err != nil {
		writeError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
