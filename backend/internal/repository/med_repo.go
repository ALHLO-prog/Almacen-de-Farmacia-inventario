package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
)

type MedicamentoRepository struct{}

func NewMedicamentoRepository() *MedicamentoRepository {
	return &MedicamentoRepository{}
}

func (r *MedicamentoRepository) List(ctx context.Context, q db.Querier) ([]domain.Medicamento, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, nombre, alt_nombre, tipo
		FROM medicamentos
		ORDER BY nombre ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list medicamentos: %w", err)
	}
	defer rows.Close()

	return scanMedicamentos(rows)
}

func (r *MedicamentoRepository) Search(ctx context.Context, q db.Querier, term, tipo string) ([]domain.Medicamento, error) {
	var clauses []string
	var args []any

	if trimmed := strings.TrimSpace(term); trimmed != "" {
		like := "%" + trimmed + "%"
		clauses = append(clauses, "(nombre LIKE ? OR alt_nombre LIKE ?)")
		args = append(args, like, like)
	}
	if trimmedTipo := strings.TrimSpace(tipo); trimmedTipo != "" {
		clauses = append(clauses, "tipo = ?")
		args = append(args, trimmedTipo)
	}

	query := "SELECT id, nombre, alt_nombre, tipo FROM medicamentos"
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY nombre ASC, id ASC"

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("search medicamentos: %w", err)
	}
	defer rows.Close()

	return scanMedicamentos(rows)
}

func (r *MedicamentoRepository) GetByID(ctx context.Context, q db.Querier, id int64) (domain.Medicamento, error) {
	var m domain.Medicamento
	var alt sql.NullString
	err := q.QueryRowContext(ctx, `
		SELECT id, nombre, alt_nombre, tipo
		FROM medicamentos
		WHERE id = ?
	`, id).Scan(&m.ID, &m.Nombre, &alt, &m.Tipo)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Medicamento{}, domain.ErrNotFound
		}
		return domain.Medicamento{}, fmt.Errorf("get medicamento: %w", err)
	}
	if alt.Valid {
		s := alt.String
		m.AltNombre = &s
	}
	return m, nil
}

func (r *MedicamentoRepository) Create(ctx context.Context, q db.Querier, nombre string, altNombre *string, tipo string) (domain.Medicamento, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO medicamentos (nombre, alt_nombre, tipo)
		VALUES (?, ?, ?)
	`, nombre, nullableString(altNombre), tipo)
	if err != nil {
		return domain.Medicamento{}, fmt.Errorf("create medicamento: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Medicamento{}, fmt.Errorf("medicamento last insert id: %w", err)
	}
	return r.GetByID(ctx, q, id)
}

func scanMedicamentos(rows *sql.Rows) ([]domain.Medicamento, error) {
	result := make([]domain.Medicamento, 0)
	for rows.Next() {
		var m domain.Medicamento
		var alt sql.NullString
		if err := rows.Scan(&m.ID, &m.Nombre, &alt, &m.Tipo); err != nil {
			return nil, fmt.Errorf("scan medicamento: %w", err)
		}
		if alt.Valid {
			s := alt.String
			m.AltNombre = &s
		}
		result = append(result, m)
	}
	return result, rows.Err()
}
