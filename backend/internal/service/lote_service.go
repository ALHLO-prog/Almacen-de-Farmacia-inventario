package service

import (
	"context"
	"errors"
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

		lote, err := s.loteRepo.Create(ctx, q, input.MedicamentoID, input.Concentracion, codigo, venc, input.Cantidad)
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
