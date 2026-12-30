package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
)

type RegistroRepository struct{}

func NewRegistroRepository() *RegistroRepository {
	return &RegistroRepository{}
}

const registroSelectBase = `
	SELECT r.id, r.medicamento_id, r.usuario_id, r.lote_id, r.fecha, r.entrada, r.salida, r.nota,
	       m.nombre, m.tipo, l.codigo, l.concentracion, u.nombre
	FROM registros r
	JOIN medicamentos m ON r.medicamento_id = m.id
	JOIN lotes l        ON r.lote_id = l.id
	JOIN usuarios u     ON r.usuario_id = u.ci
`

func (r *RegistroRepository) Create(ctx context.Context, q db.Querier, medID, usuarioID, loteID int64, fecha string, entrada, salida int, nota string) (int64, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO registros (medicamento_id, usuario_id, lote_id, fecha, entrada, salida, nota)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, medID, usuarioID, loteID, fecha, entrada, salida, nota)
	if err != nil {
		return 0, fmt.Errorf("create registro: %w", err)
	}
	return res.LastInsertId()
}

func (r *RegistroRepository) GetByID(ctx context.Context, q db.Querier, id int64) (domain.Registro, error) {
	var reg domain.Registro
	var conc sql.NullString
	err := q.QueryRowContext(ctx, registroSelectBase+" WHERE r.id = ?", id).Scan(
		&reg.ID, &reg.MedicamentoID, &reg.UsuarioID, &reg.LoteID, &reg.Fecha,
		&reg.Entrada, &reg.Salida, &reg.Nota,
		&reg.MedicamentoNombre, &reg.Tipo, &reg.CodigoLote, &conc, &reg.NombreUsuario,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Registro{}, domain.ErrNotFound
		}
		return domain.Registro{}, fmt.Errorf("get registro: %w", err)
	}
	if conc.Valid {
		s := conc.String
		reg.Concentracion = &s
	}
	return reg, nil
}

func (r *RegistroRepository) List(ctx context.Context, q db.Querier, limit, offset int) ([]domain.Registro, error) {
	query := registroSelectBase + " ORDER BY r.fecha DESC, r.id DESC"
	var args []any
	if limit > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, limit, offset)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list registros: %w", err)
	}
	defer rows.Close()

	return scanRegistros(rows)
}

func (r *RegistroRepository) UpdateNota(ctx context.Context, q db.Querier, id int64, nota string) (bool, error) {
	res, err := q.ExecContext(ctx, `UPDATE registros SET nota = ? WHERE id = ?`, nota, id)
	if err != nil {
		return false, fmt.Errorf("update registro nota: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("update registro nota rows affected: %w", err)
	}
	return n > 0, nil
}

// ListByDateRange returns registros whose ISO-8601 fecha falls in [startISO, endISOExclusive),
// ordered chronologically ascending for monthly reports.
func (r *RegistroRepository) ListByDateRange(ctx context.Context, q db.Querier, startISO, endISOExclusive string) ([]domain.Registro, error) {
	rows, err := q.QueryContext(ctx,
		registroSelectBase+" WHERE r.fecha >= ? AND r.fecha < ? ORDER BY r.fecha ASC, r.id ASC",
		startISO, endISOExclusive,
	)
	if err != nil {
		return nil, fmt.Errorf("list registros by date range: %w", err)
	}
	defer rows.Close()

	return scanRegistros(rows)
}

// ListByLote returns all movements for a specific lote ordered newest first.
func (r *RegistroRepository) ListByLote(ctx context.Context, q db.Querier, loteID int64, limit int) ([]domain.Registro, error) {
	query := registroSelectBase + " WHERE r.lote_id = ? ORDER BY r.fecha DESC, r.id DESC"
	args := []any{loteID}
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list registros by lote: %w", err)
	}
	defer rows.Close()

	return scanRegistros(rows)
}

func scanRegistros(rows *sql.Rows) ([]domain.Registro, error) {
	result := make([]domain.Registro, 0)
	for rows.Next() {
		var reg domain.Registro
		var conc sql.NullString
		if err := rows.Scan(
			&reg.ID, &reg.MedicamentoID, &reg.UsuarioID, &reg.LoteID, &reg.Fecha,
			&reg.Entrada, &reg.Salida, &reg.Nota,
			&reg.MedicamentoNombre, &reg.Tipo, &reg.CodigoLote, &conc, &reg.NombreUsuario,
		); err != nil {
			return nil, fmt.Errorf("scan registro: %w", err)
		}
		if conc.Valid {
			s := conc.String
			reg.Concentracion = &s
		}
		result = append(result, reg)
	}
	return result, rows.Err()
}
