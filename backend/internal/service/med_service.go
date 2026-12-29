package service

import (
	"context"
	"strings"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
	"farmacia-inventario/backend/internal/events"
	"farmacia-inventario/backend/internal/repository"
)

type MedicamentoService struct {
	db      *db.DB
	medRepo *repository.MedicamentoRepository
	hub     *events.Hub
}

func NewMedicamentoService(database *db.DB, medRepo *repository.MedicamentoRepository, hub *events.Hub) *MedicamentoService {
	return &MedicamentoService{
		db:      database,
		medRepo: medRepo,
		hub:     hub,
	}
}

type CreateMedicamentoInput struct {
	Nombre    string  `json:"nombre"`
	AltNombre *string `json:"alt_nombre"`
	Tipo      string  `json:"tipo"`
}

func (s *MedicamentoService) List(ctx context.Context) ([]domain.Medicamento, error) {
	return s.medRepo.List(ctx, s.db.Read)
}

func (s *MedicamentoService) Search(ctx context.Context, query, tipo string) ([]domain.Medicamento, error) {
	return s.medRepo.Search(ctx, s.db.Read, query, tipo)
}

func (s *MedicamentoService) Create(ctx context.Context, input CreateMedicamentoInput) (domain.Medicamento, error) {
	nombre := strings.TrimSpace(input.Nombre)
	tipo := strings.TrimSpace(input.Tipo)
	if nombre == "" || tipo == "" {
		return domain.Medicamento{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "Nombre y tipo del medicamento son obligatorios.")
	}

	created, err := s.medRepo.Create(ctx, s.db.Write, nombre, input.AltNombre, tipo)
	if err != nil {
		return domain.Medicamento{}, err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventMedsUpdated, created.ID, false)
	}
	return created, nil
}
