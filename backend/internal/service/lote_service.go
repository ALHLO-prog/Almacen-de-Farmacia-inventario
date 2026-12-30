package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
	"farmacia-inventario/backend/internal/events"
	"farmacia-inventario/backend/internal/repository"
)

type LoteService struct {
	db      *db.DB
	loteRepo *repository.LoteRepository
	medRepo  *repository.MedicamentoRepository
	regRepo  *repository.RegistroRepository
	hub      *events.Hub
}

func NewLoteService(
	database *db.DB,
	loteRepo *repository.LoteRepository,
	medRepo *repository.MedicamentoRepository,
	regRepo *repository.RegistroRepository,
	hub *events.Hub,
) *LoteService {
	return &LoteService{
		db:       database,
		loteRepo: loteRepo,
		medRepo:  medRepo,
		regRepo:  regRepo,
		hub:      hub,
	}
}

type CreateLoteInput struct {
	MedicamentoID int64   `json:"medicamento_id"`
	Codigo        string  `json:"codigo"`
	CodigoBarras  *string `json:"codigo_barras"`
	Concentracion *string `json:"concentracion"`
	Vencimiento   *string `json:"vencimiento"`
	Cantidad      int     `json:"cantidad"`
}

func (s *LoteService) ListByMedicamento(ctx context.Context, medicamentoID int64) ([]domain.Lote, error) {
	if medicamentoID <= 0 {
		return nil, domain.NewAppError(domain.ErrInvalidInput, "INVALID_MED_ID", "ID de medicamento no válido.")
	}
	if _, err := s.medRepo.GetByID(ctx, s.db.Read, medicamentoID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewAppError(domain.ErrNotFound, "MED_NOT_FOUND", "El medicamento no existe.")
		}
		return nil, err
	}
	return s.loteRepo.ListByMedicamento(ctx, s.db.Read, medicamentoID)
}

func (s *LoteService) ListVencimientos(ctx context.Context, days int) (domain.VencimientosResponse, error) {
	if days <= 0 {
		days = 30
	}
	if days > 365 {
		days = 365
	}

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	cutoff := today.AddDate(0, 0, days).Format("2006-01-02")

	rows, err := s.loteRepo.ListExpiringOrExpired(ctx, s.db.Read, cutoff)
	if err != nil {
		return domain.VencimientosResponse{}, err
	}

	resp := domain.VencimientosResponse{
		Vencidos:  make([]domain.LoteVencimiento, 0),
		PorVencer: make([]domain.LoteVencimiento, 0),
	}

	for _, item := range rows {
		expDate, ok := parseExpiryDate(item.Vencimiento, today.Location())
		if !ok {
			continue
		}
		diffDays := int(expDate.Sub(today).Hours() / 24)
		item.DiasRestantes = diffDays
		if diffDays < 0 {
			resp.Vencidos = append(resp.Vencidos, item)
		} else if diffDays <= days {
			resp.PorVencer = append(resp.PorVencer, item)
		}
	}

	return resp, nil
}

// IsLoteExpired returns true when a lote has a valid expiry date strictly before today.
func IsLoteExpired(vencimiento *string, now time.Time) bool {
	if vencimiento == nil {
		return false
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	expDate, ok := parseExpiryDate(*vencimiento, now.Location())
	if !ok {
		return false
	}
	return expDate.Before(today)
}

func parseExpiryDate(raw string, loc *time.Location) (time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) < 10 {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", trimmed[:10], loc)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func (s *LoteService) Create(ctx context.Context, actor domain.Usuario, input CreateLoteInput) (domain.Lote, error) {
	codigo := strings.TrimSpace(input.Codigo)
	if input.MedicamentoID <= 0 || codigo == "" {
		return domain.Lote{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "Medicamento y código de lote son obligatorios.")
	}
	if input.Cantidad < 0 {
		return domain.Lote{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_STOCK", "La cantidad inicial no puede ser negativa.")
	}

	venc, err := normalizeDatePtr(input.Vencimiento)
	if err != nil {
		return domain.Lote{}, err
	}

	var created domain.Lote
	err = s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		if _, err := s.medRepo.GetByID(ctx, q, input.MedicamentoID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewAppError(domain.ErrNotFound, "MED_NOT_FOUND", "El medicamento no existe.")
			}
			return err
		}

		lote, err := s.loteRepo.Create(ctx, q, input.MedicamentoID, input.Concentracion, codigo, input.CodigoBarras, venc, input.Cantidad)
		if err != nil {
			return err
		}

		if input.Cantidad > 0 {
			now := time.Now().UTC().Format(time.RFC3339)
			if _, err := s.regRepo.Create(ctx, q, lote.MedicamentoID, actor.CI, lote.ID, now, input.Cantidad, 0, "Registro inicial de lote"); err != nil {
				return err
			}
		}

		created = lote
		return nil
	})
	if err != nil {
		return domain.Lote{}, err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventLotesUpdated, created.MedicamentoID, false)
		if input.Cantidad > 0 {
			s.hub.Publish(events.EventRegistrosUpdated, created.ID, false)
		}
	}
	return created, nil
}

func (s *LoteService) UpdateCodigoBarras(ctx context.Context, actor domain.Usuario, loteID int64, rawCode *string) (domain.Lote, error) {
	if loteID <= 0 {
		return domain.Lote{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_LOTE_ID", "ID de lote no válido.")
	}
	var cleaned *string
	if rawCode != nil {
		trimmed := strings.TrimSpace(*rawCode)
		if len(trimmed) > 128 {
			return domain.Lote{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_BARCODE", "El código de barras es demasiado largo (máx. 128 caracteres).")
		}
		if trimmed != "" {
			cleaned = &trimmed
		}
	}

	var updated domain.Lote
	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		l, err := s.loteRepo.UpdateCodigoBarras(ctx, q, loteID, cleaned)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewAppError(domain.ErrNotFound, "LOTE_NOT_FOUND", "El lote indicado no existe.")
			}
			return err
		}
		newLabel := "sin asignar"
		if l.CodigoBarras != nil && *l.CodigoBarras != "" {
			newLabel = *l.CodigoBarras
		}
		if err := repository.RecordAudit(
			ctx, q, actor,
			"codigo_barras_editado", "lote", fmt.Sprintf("%d", l.ID),
			fmt.Sprintf("Lote %s: código de barras actualizado a %s", l.Codigo, newLabel),
		); err != nil {
			return err
		}
		updated = l
		return nil
	})
	if err != nil {
		return domain.Lote{}, err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventLotesUpdated, updated.MedicamentoID, false)
		s.hub.Publish(events.EventAuditUpdated, updated.ID, true)
	}
	return updated, nil
}

func (s *LoteService) LookupByCode(ctx context.Context, rawCode string) (domain.LoteLookupResult, error) {
	code := strings.TrimSpace(rawCode)
	if code == "" {
		return domain.LoteLookupResult{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_CODE", "Debes indicar un código de barras o código de lote.")
	}
	res, err := s.loteRepo.LookupByCode(ctx, s.db.Read, code)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.LoteLookupResult{}, domain.NewAppError(domain.ErrNotFound, "LOTE_NOT_FOUND", "No se encontró ningún lote con ese código.")
		}
		return domain.LoteLookupResult{}, err
	}
	return res, nil
}

func (s *LoteService) ListRegistrosByLote(ctx context.Context, loteID int64) ([]domain.Registro, error) {
	if loteID <= 0 {
		return nil, domain.NewAppError(domain.ErrInvalidInput, "INVALID_LOTE_ID", "ID de lote no válido.")
	}
	if _, err := s.loteRepo.GetByID(ctx, s.db.Read, loteID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewAppError(domain.ErrNotFound, "LOTE_NOT_FOUND", "El lote indicado no existe.")
		}
		return nil, err
	}
	return s.regRepo.ListByLote(ctx, s.db.Read, loteID, 200)
}

func normalizeDatePtr(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}
	if len(trimmed) == 7 {
		if _, err := time.Parse("2006-01", trimmed); err != nil {
			return nil, domain.NewAppError(domain.ErrInvalidInput, "INVALID_DATE", "Formato de fecha de vencimiento inválido (usa YYYY-MM o YYYY-MM-DD).")
		}
		full := trimmed + "-01"
		return &full, nil
	}
	if _, err := time.Parse("2006-01-02", trimmed); err != nil {
		return nil, domain.NewAppError(domain.ErrInvalidInput, "INVALID_DATE", "Formato de fecha de vencimiento inválido (usa YYYY-MM-DD).")
	}
	return &trimmed, nil
}
