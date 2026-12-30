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

type PedidoService struct {
	db         *db.DB
	pedidoRepo *repository.PedidoRepository
	loteRepo   *repository.LoteRepository
	regRepo    *repository.RegistroRepository
	hub        *events.Hub
}

func NewPedidoService(
	database *db.DB,
	pedidoRepo *repository.PedidoRepository,
	loteRepo *repository.LoteRepository,
	regRepo *repository.RegistroRepository,
	hub *events.Hub,
) *PedidoService {
	return &PedidoService{
		db:         database,
		pedidoRepo: pedidoRepo,
		loteRepo:   loteRepo,
		regRepo:    regRepo,
		hub:        hub,
	}
}

type CreatePedidoItem struct {
	MedicamentoID int64  `json:"medicamento_id"`
	LoteID        int64  `json:"lote_id"`
	Cantidad      int    `json:"cantidad"`
	Fecha         string `json:"fecha"`
}

type CreatePedidoBulkInput struct {
	Items []CreatePedidoItem `json:"items"`
	Fecha string             `json:"fecha"`
}

type UpdatePedidoInput struct {
	Cantidad        int `json:"cantidad"`
	ExpectedVersion int `json:"expected_version"`
}

type AcceptPedidoItem struct {
	ID                    int64  `json:"id"`
	ExpectedPedidoVersion int    `json:"expected_pedido_version"`
	ExpectedLoteVersion   int    `json:"expected_lote_version"`
	Entrada               int    `json:"entrada"`
	Salida                int    `json:"salida"`
	Nota                  string `json:"nota"`
}

func (s *PedidoService) List(ctx context.Context, dia, estado string) ([]domain.Pedido, error) {
	if trimmedDia := strings.TrimSpace(dia); trimmedDia != "" {
		if _, err := time.Parse("2006-01-02", trimmedDia); err != nil {
			return nil, domain.NewAppError(domain.ErrInvalidInput, "INVALID_DATE", "Formato de fecha inválido (usa YYYY-MM-DD).")
		}
	}
	if trimmedEstado := strings.TrimSpace(estado); trimmedEstado != "" && !domain.IsValidEstado(trimmedEstado) {
		return nil, domain.NewAppError(domain.ErrInvalidInput, "INVALID_STATE", "Estado de pedido no válido.")
	}
	return s.pedidoRepo.List(ctx, s.db.Read, dia, estado)
}

func (s *PedidoService) CreateBulk(ctx context.Context, actor domain.Usuario, input CreatePedidoBulkInput) ([]domain.Pedido, error) {
	if len(input.Items) == 0 {
		return nil, domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "Se requiere al menos un item para el pedido.")
	}

	defaultFecha := strings.TrimSpace(input.Fecha)
	if defaultFecha == "" {
		defaultFecha = time.Now().UTC().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", defaultFecha); err != nil {
		return nil, domain.NewAppError(domain.ErrInvalidInput, "INVALID_DATE", "Formato de fecha inválido (usa YYYY-MM-DD).")
	}

	createdIDs := make([]int64, 0, len(input.Items))
	nowISO := time.Now().UTC().Format(time.RFC3339)

	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		requestedByLote := make(map[int64]int)
		for _, item := range input.Items {
			if item.MedicamentoID <= 0 || item.LoteID <= 0 || item.Cantidad <= 0 {
				return domain.NewAppError(domain.ErrInvalidInput, "INVALID_ITEM", "Cada item requiere medicamento, lote y cantidad mayor a cero.")
			}

			lote, err := s.loteRepo.GetByID(ctx, q, item.LoteID)
			if err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					return domain.NewAppError(domain.ErrNotFound, "LOTE_NOT_FOUND", fmt.Sprintf("El lote %d no existe.", item.LoteID))
				}
				return err
			}
			if lote.MedicamentoID != item.MedicamentoID {
				return domain.NewAppError(domain.ErrInvalidInput, "LOTE_MED_MISMATCH", "El lote no pertenece al medicamento indicado.")
			}
			if lote.Cantidad <= 0 {
				return domain.NewAppError(domain.ErrInsufficientStock, "ZERO_STOCK", fmt.Sprintf("El lote %s no tiene stock disponible.", lote.Codigo))
			}
			if IsLoteExpired(lote.Vencimiento, time.Now()) {
				return domain.NewAppError(domain.ErrInvalidInput, "LOTE_EXPIRED", fmt.Sprintf("El lote %s está vencido y no puede agregarse al pedido.", lote.Codigo))
			}
			requestedByLote[lote.ID] += item.Cantidad
			if requestedByLote[lote.ID] > lote.Cantidad {
				return domain.NewAppError(
					domain.ErrInsufficientStock,
					"INSUFFICIENT_STOCK",
					fmt.Sprintf("La cantidad solicitada para el lote %s (%d) supera el stock disponible (%d).", lote.Codigo, requestedByLote[lote.ID], lote.Cantidad),
				)
			}

			fecha := strings.TrimSpace(item.Fecha)
			if fecha == "" {
				fecha = defaultFecha
			} else if _, err := time.Parse("2006-01-02", fecha); err != nil {
				return domain.NewAppError(domain.ErrInvalidInput, "INVALID_DATE", "Formato de fecha de item inválido (usa YYYY-MM-DD).")
			}

			id, err := s.pedidoRepo.Create(ctx, q, actor.CI, item.MedicamentoID, item.LoteID, item.Cantidad, fecha, nowISO)
			if err != nil {
				return err
			}
			createdIDs = append(createdIDs, id)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	created := make([]domain.Pedido, 0, len(createdIDs))
	for _, id := range createdIDs {
		p, err := s.pedidoRepo.GetByID(ctx, s.db.Read, id)
		if err == nil {
			created = append(created, p)
		}
	}

	if s.hub != nil {
		s.hub.Publish(events.EventPedidosUpdated, 0, false)
	}
	return created, nil
}

func (s *PedidoService) UpdateCantidad(ctx context.Context, id int64, input UpdatePedidoInput) (domain.Pedido, error) {
	if id <= 0 || input.Cantidad <= 0 || input.ExpectedVersion <= 0 {
		return domain.Pedido{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "ID, cantidad (>0) y expected_version (>0) son obligatorios.")
	}

	nowISO := time.Now().UTC().Format(time.RFC3339)
	var updated domain.Pedido
	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		ok, err := s.pedidoRepo.UpdateCantidad(ctx, q, id, input.ExpectedVersion, input.Cantidad, nowISO)
		if err != nil {
			return err
		}
		if !ok {
			return s.classifyPedidoMutationFailure(ctx, q, id)
		}
		p, err := s.pedidoRepo.GetByID(ctx, q, id)
		if err != nil {
			return err
		}
		updated = p
		return nil
	})
	if err != nil {
		return domain.Pedido{}, err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventPedidosUpdated, id, false)
	}
	return updated, nil
}

func (s *PedidoService) AcceptBulk(ctx context.Context, actor domain.Usuario, movimientos []AcceptPedidoItem) error {
	if len(movimientos) == 0 {
		return domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "Debes enviar al menos un movimiento para aceptar.")
	}

	nowISO := time.Now().UTC().Format(time.RFC3339)
	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		// Track per-lote version increments within this transaction so multiple
		// pending orders referencing the same lote can be accepted atomically.
		loteVersionOffset := make(map[int64]int)

		for _, mov := range movimientos {
			if mov.ID <= 0 || mov.ExpectedPedidoVersion <= 0 || mov.ExpectedLoteVersion <= 0 {
				return domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "Cada movimiento requiere id, expected_pedido_version y expected_lote_version.")
			}
			if mov.Entrada < 0 || mov.Salida < 0 || (mov.Entrada == 0 && mov.Salida == 0) {
				return domain.NewAppError(domain.ErrInvalidInput, "INVALID_QUANTITY", "Entrada o salida debe ser mayor a cero y sin negativos.")
			}
			if len(mov.Nota) > maxNotaLen {
				return domain.NewAppError(domain.ErrInvalidInput, "NOTE_TOO_LONG", "La nota no puede superar los 500 caracteres.")
			}

			pedido, err := s.pedidoRepo.GetByID(ctx, q, mov.ID)
			if err != nil {
				if errors.Is(err, domain.ErrNotFound) {
					return domain.NewAppError(domain.ErrNotFound, "PEDIDO_NOT_FOUND", fmt.Sprintf("El pedido %d no existe.", mov.ID))
				}
				return err
			}
			if pedido.Estado != domain.EstadoPendiente {
				return domain.NewAppError(domain.ErrInvalidState, "INVALID_STATE", fmt.Sprintf("El pedido %d ya fue procesado (%s).", pedido.ID, pedido.Estado))
			}
			if pedido.Version != mov.ExpectedPedidoVersion {
				return domain.NewAppError(domain.ErrVersionConflict, "VERSION_CONFLICT", fmt.Sprintf("El pedido %d fue modificado por otro usuario. Recarga e intenta de nuevo.", pedido.ID))
			}

			expectedLoteVersion := mov.ExpectedLoteVersion + loteVersionOffset[pedido.LoteID]
			delta := mov.Entrada - mov.Salida
			ok, err := s.loteRepo.ApplyStockDelta(ctx, q, pedido.LoteID, expectedLoteVersion, delta)
			if err != nil {
				return err
			}
			if !ok {
				return classifyLoteMutationFailure(ctx, q, s.loteRepo, pedido.LoteID, expectedLoteVersion, delta)
			}
			loteVersionOffset[pedido.LoteID]++

			nota := strings.TrimSpace(mov.Nota)
			if nota == "" {
				nota = fmt.Sprintf("Salida por pedido #%d", pedido.ID)
			}
			if _, err := s.regRepo.Create(ctx, q, pedido.MedicamentoID, actor.CI, pedido.LoteID, nowISO, mov.Entrada, mov.Salida, nota); err != nil {
				return err
			}

			transitioned, err := s.pedidoRepo.TransitionEstado(ctx, q, pedido.ID, mov.ExpectedPedidoVersion, domain.EstadoCompletado, nowISO)
			if err != nil {
				return err
			}
			if !transitioned {
				return s.classifyPedidoMutationFailure(ctx, q, pedido.ID)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventPedidosUpdated, 0, false)
		s.hub.Publish(events.EventLotesUpdated, 0, false)
		s.hub.Publish(events.EventRegistrosUpdated, 0, false)
	}
	return nil
}

func (s *PedidoService) Reject(ctx context.Context, actor domain.Usuario, id int64, expectedVersion int) (domain.Pedido, error) {
	if !domain.IsManagerRole(actor.Cargo) {
		return domain.Pedido{}, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "Solo el jefe de almacén o asistente pueden rechazar pedidos.")
	}
	if id <= 0 || expectedVersion <= 0 {
		return domain.Pedido{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "ID y expected_version son obligatorios.")
	}

	nowISO := time.Now().UTC().Format(time.RFC3339)
	var updated domain.Pedido
	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		ok, err := s.pedidoRepo.TransitionEstado(ctx, q, id, expectedVersion, domain.EstadoRechazado, nowISO)
		if err != nil {
			return err
		}
		if !ok {
			return s.classifyPedidoMutationFailure(ctx, q, id)
		}
		p, err := s.pedidoRepo.GetByID(ctx, q, id)
		if err != nil {
			return err
		}
		updated = p
		return nil
	})
	if err != nil {
		return domain.Pedido{}, err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventPedidosUpdated, id, false)
	}
	return updated, nil
}

func (s *PedidoService) classifyPedidoMutationFailure(ctx context.Context, q db.Querier, id int64) error {
	p, err := s.pedidoRepo.GetByID(ctx, q, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.NewAppError(domain.ErrNotFound, "PEDIDO_NOT_FOUND", "Pedido no encontrado.")
		}
		return err
	}
	if p.Estado != domain.EstadoPendiente {
		return domain.NewAppError(domain.ErrInvalidState, "INVALID_STATE", fmt.Sprintf("El pedido ya fue procesado (%s).", p.Estado))
	}
	return domain.NewAppError(domain.ErrVersionConflict, "VERSION_CONFLICT", "El pedido fue modificado por otro usuario. Recarga e intenta de nuevo.")
}
