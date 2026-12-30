package repository

import (
	"context"
	"fmt"
	"time"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
)

type AuditRepository struct{}

func NewAuditRepository() *AuditRepository {
	return &AuditRepository{}
}

// RecordAudit writes an immutable audit entry inside the caller's transaction/querier.
func RecordAudit(
	ctx context.Context,
	q db.Querier,
	actor domain.Usuario,
	accion string,
	entidad string,
	entidadID string,
	detalle string,
) error {
	nowISO := time.Now().UTC().Format(time.RFC3339)
	_, err := q.ExecContext(ctx, `
		INSERT INTO audit_log (fecha, actor_ci, actor_nombre, accion, entidad, entidad_id, detalle)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, nowISO, actor.CI, actor.Nombre, accion, entidad, entidadID, detalle)
	if err != nil {
		return fmt.Errorf("insert audit_log: %w", err)
	}
	return nil
}

func (r *AuditRepository) List(ctx context.Context, q db.Querier, limit, offset int) ([]domain.AuditEntry, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, fecha, actor_ci, actor_nombre, accion, entidad, entidad_id, detalle
		FROM audit_log
		ORDER BY fecha DESC, id DESC
		LIMIT ? OFFSET ?
	`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list audit_log: %w", err)
	}
	defer rows.Close()

	result := make([]domain.AuditEntry, 0)
	for rows.Next() {
		var e domain.AuditEntry
		if err := rows.Scan(
			&e.ID,
			&e.Fecha,
			&e.ActorCI,
			&e.ActorNombre,
			&e.Accion,
			&e.Entidad,
			&e.EntidadID,
			&e.Detalle,
		); err != nil {
			return nil, fmt.Errorf("scan audit_log: %w", err)
		}
		result = append(result, e)
	}
	return result, rows.Err()
}
