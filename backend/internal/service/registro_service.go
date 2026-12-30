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

const (
	maxNotaLen     = 500
	defaultLimit   = 200
	maxQueryLimit  = 1000
)

type RegistroService struct {
	db       *db.DB
	regRepo  *repository.RegistroRepository
	loteRepo *repository.LoteRepository
	hub      *events.Hub
}

func NewRegistroService(
	database *db.DB,
	regRepo *repository.RegistroRepository,
	loteRepo *repository.LoteRepository,
	hub *events.Hub,
) *RegistroService {
	return &RegistroService{
		db:       database,
		regRepo:  regRepo,
		loteRepo: loteRepo,
		hub:      hub,
	}
}

type DirectMovementInput struct {
	MedicamentoID   int64  `json:"medicamento_id"`
	LoteID          int64  `json:"lote_id"`
	ExpectedVersion int    `json:"expected_version"`
	Entrada         int    `json:"entrada"`
	Salida          int    `json:"salida"`
	Nota            string `json:"nota"`
}

type DirectMovementResult struct {
	Registro domain.Registro `json:"registro"`
	Lote     domain.Lote     `json:"lote"`
}

func (s *RegistroService) List(ctx context.Context, limit, offset int) ([]domain.Registro, error) {
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxQueryLimit {
		limit = maxQueryLimit
	}
	if offset < 0 {
		offset = 0
	}
	return s.regRepo.List(ctx, s.db.Read, limit, offset)
}

func (s *RegistroService) CreateDirectMovement(ctx context.Context, actor domain.Usuario, input DirectMovementInput) (DirectMovementResult, error) {
	if input.MedicamentoID <= 0 || input.LoteID <= 0 || input.ExpectedVersion <= 0 {
		return DirectMovementResult{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "Medicamento, lote y expected_version son obligatorios.")
	}
	if input.Entrada < 0 || input.Salida < 0 || (input.Entrada == 0 && input.Salida == 0) {
		return DirectMovementResult{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_QUANTITY", "Debes indicar una entrada o salida mayor a cero y sin negativos.")
	}
	nota := strings.TrimSpace(input.Nota)
	if len(nota) > maxNotaLen {
		return DirectMovementResult{}, domain.NewAppError(domain.ErrInvalidInput, "NOTE_TOO_LONG", "La nota no puede superar los 500 caracteres.")
	}
	if nota == "" {
		nota = "Ajuste manual de inventario"
	}

	delta := input.Entrada - input.Salida
	nowISO := time.Now().UTC().Format(time.RFC3339)

	var result DirectMovementResult
	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		lote, err := s.loteRepo.GetByID(ctx, q, input.LoteID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewAppError(domain.ErrNotFound, "LOTE_NOT_FOUND", "El lote especificado no existe.")
			}
			return err
		}
		if lote.MedicamentoID != input.MedicamentoID {
			return domain.NewAppError(domain.ErrInvalidInput, "LOTE_MED_MISMATCH", "El lote no pertenece al medicamento especificado.")
		}

		ok, err := s.loteRepo.ApplyStockDelta(ctx, q, input.LoteID, input.ExpectedVersion, delta)
		if err != nil {
			return err
		}
		if !ok {
			return classifyLoteMutationFailure(ctx, q, s.loteRepo, input.LoteID, input.ExpectedVersion, delta)
		}

		regID, err := s.regRepo.Create(ctx, q, input.MedicamentoID, actor.CI, input.LoteID, nowISO, input.Entrada, input.Salida, nota)
		if err != nil {
			return err
		}

		updatedLote, err := s.loteRepo.GetByID(ctx, q, input.LoteID)
		if err != nil {
			return err
		}
		createdReg, err := s.regRepo.GetByID(ctx, q, regID)
		if err != nil {
			return err
		}

		result = DirectMovementResult{
			Registro: createdReg,
			Lote:     updatedLote,
		}
		return nil
	})
	if err != nil {
		return DirectMovementResult{}, err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventLotesUpdated, result.Lote.MedicamentoID, false)
		s.hub.Publish(events.EventRegistrosUpdated, result.Registro.ID, false)
	}
	return result, nil
}

func (s *RegistroService) UpdateNota(ctx context.Context, actor domain.Usuario, id int64, nota string) (domain.Registro, error) {
	if id <= 0 {
		return domain.Registro{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_ID", "ID de registro no válido.")
	}
	nota = strings.TrimSpace(nota)
	if len(nota) > maxNotaLen {
		return domain.Registro{}, domain.NewAppError(domain.ErrInvalidInput, "NOTE_TOO_LONG", "La nota no puede superar los 500 caracteres.")
	}

	var updated domain.Registro
	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		prev, err := s.regRepo.GetByID(ctx, q, id)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewAppError(domain.ErrNotFound, "REGISTRO_NOT_FOUND", "Registro no encontrado.")
			}
			return err
		}
		ok, err := s.regRepo.UpdateNota(ctx, q, id, nota)
		if err != nil {
			return err
		}
		if !ok {
			return domain.NewAppError(domain.ErrNotFound, "REGISTRO_NOT_FOUND", "Registro no encontrado.")
		}
		reg, err := s.regRepo.GetByID(ctx, q, id)
		if err != nil {
			return err
		}
		if prev.Nota != nota {
			if err := repository.RecordAudit(
				ctx, q, actor,
				"nota_editada", "registro", fmt.Sprintf("%d", id),
				fmt.Sprintf("Registro #%d (%s / lote %s): \"%s\" → \"%s\"", id, reg.MedicamentoNombre, reg.CodigoLote, prev.Nota, nota),
			); err != nil {
				return err
			}
		}
		updated = reg
		return nil
	})
	if err != nil {
		return domain.Registro{}, err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventRegistrosUpdated, id, false)
		s.hub.Publish(events.EventAuditUpdated, id, true)
	}
	return updated, nil
}

func classifyLoteMutationFailure(ctx context.Context, q db.Querier, repo *repository.LoteRepository, loteID int64, expectedVersion int, delta int) error {
	lote, err := repo.GetByID(ctx, q, loteID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.NewAppError(domain.ErrNotFound, "LOTE_NOT_FOUND", "El lote especificado no existe.")
		}
		return err
	}
	if lote.Version != expectedVersion {
		return domain.NewAppError(domain.ErrVersionConflict, "VERSION_CONFLICT", "El lote fue modificado por otro usuario. Recarga e intenta de nuevo.")
	}
	if lote.Cantidad+delta < 0 {
		return domain.NewAppError(domain.ErrInsufficientStock, "INSUFFICIENT_STOCK", "No hay suficiente stock en este lote para procesar la salida.")
	}
	return domain.NewAppError(domain.ErrConflict, "LOTE_CONFLICT", "No se pudo actualizar el stock del lote.")
}
