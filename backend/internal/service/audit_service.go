package service

import (
	"context"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
	"farmacia-inventario/backend/internal/repository"
)

type AuditService struct {
	db        *db.DB
	auditRepo *repository.AuditRepository
}

func NewAuditService(database *db.DB, auditRepo *repository.AuditRepository) *AuditService {
	return &AuditService{
		db:        database,
		auditRepo: auditRepo,
	}
}

func (s *AuditService) List(ctx context.Context, actor domain.Usuario, limit, offset int) ([]domain.AuditEntry, error) {
	if !domain.IsManagerRole(actor.Cargo) {
		return nil, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "Solo el jefe de almacén o asistente puede ver el historial de cambios.")
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	if offset < 0 {
		offset = 0
	}
	return s.auditRepo.List(ctx, s.db.Read, limit, offset)
}
