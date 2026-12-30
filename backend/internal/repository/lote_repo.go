package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
)

type LoteRepository struct{}

func NewLoteRepository() *LoteRepository {
	return &LoteRepository{}
}

func (r *LoteRepository) ListByMedicamento(ctx context.Context, q db.Querier, medicamentoID int64) ([]domain.Lote, error) {
	rows, err := q.QueryContext(ctx, `
		WITH latest_out AS (
			SELECT l.id AS lote_id,
			       ROW_NUMBER() OVER (
			           PARTITION BY LOWER(TRIM(COALESCE(l.concentracion, '')))
			           ORDER BY r.fecha DESC, r.id DESC
			       ) AS rn
			FROM registros r
			JOIN lotes l ON l.id = r.lote_id
			WHERE r.medicamento_id = ?
			  AND r.salida > 0
			  AND l.cantidad > 0
		)
		SELECT l.id, l.medicamento_id, l.concentracion, l.codigo, l.vencimiento, l.cantidad, l.version,
		       CASE WHEN lo.lote_id IS NOT NULL THEN 1 ELSE 0 END AS ultimo_salida
		FROM lotes l
		LEFT JOIN latest_out lo ON lo.lote_id = l.id AND lo.rn = 1
		WHERE l.medicamento_id = ?
		ORDER BY LOWER(TRIM(COALESCE(l.concentracion, ''))) ASC,
		         CASE WHEN lo.lote_id IS NOT NULL THEN 0 ELSE 1 END ASC,
		         CASE WHEN l.vencimiento IS NULL OR l.vencimiento = '' THEN 1 ELSE 0 END ASC,
		         l.vencimiento ASC,
		         l.id ASC
	`, medicamentoID, medicamentoID)
	if err != nil {
		return nil, fmt.Errorf("list lotes by medicamento: %w", err)
	}
	defer rows.Close()

	result := make([]domain.Lote, 0)
	for rows.Next() {
		l, err := scanLoteWithUltimoSalida(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, l)
	}
	return result, rows.Err()
}

// ListInventorySnapshot returns all in-stock lotes (cantidad > 0) joined with medicamento metadata.
// Zero-stock lotes and alt_nombre are intentionally excluded from the export.
func (r *LoteRepository) ListInventorySnapshot(ctx context.Context, q db.Querier) ([]domain.InventoryExportRow, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT m.id, m.nombre, m.tipo,
		       l.id, l.codigo, l.concentracion, l.vencimiento, l.cantidad
		FROM medicamentos m
		JOIN lotes l ON l.medicamento_id = m.id
		WHERE l.cantidad > 0
		ORDER BY LOWER(TRIM(m.nombre)) ASC,
		         LOWER(TRIM(m.tipo)) ASC,
		         LOWER(TRIM(COALESCE(l.concentracion, ''))) ASC,
		         CASE WHEN l.vencimiento IS NULL OR l.vencimiento = '' THEN 1 ELSE 0 END ASC,
		         l.vencimiento ASC,
		         l.id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list inventory snapshot: %w", err)
	}
	defer rows.Close()

	result := make([]domain.InventoryExportRow, 0)
	for rows.Next() {
		var row domain.InventoryExportRow
		var conc, venc sql.NullString
		if err := rows.Scan(
			&row.MedicamentoID,
			&row.MedicamentoNombre,
			&row.MedicamentoTipo,
			&row.LoteID,
			&row.LoteCodigo,
			&conc,
			&venc,
			&row.Cantidad,
		); err != nil {
			return nil, fmt.Errorf("scan inventory snapshot row: %w", err)
		}
		if conc.Valid {
			s := conc.String
			row.Concentracion = &s
		}
		if venc.Valid {
			s := venc.String
			row.Vencimiento = &s
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func (r *LoteRepository) GetByID(ctx context.Context, q db.Querier, id int64) (domain.Lote, error) {
	row := q.QueryRowContext(ctx, `
		SELECT id, medicamento_id, concentracion, codigo, vencimiento, cantidad, version
		FROM lotes
		WHERE id = ?
	`, id)
	var l domain.Lote
	var conc, venc sql.NullString
	if err := row.Scan(&l.ID, &l.MedicamentoID, &conc, &l.Codigo, &venc, &l.Cantidad, &l.Version); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Lote{}, domain.ErrNotFound
		}
		return domain.Lote{}, fmt.Errorf("get lote: %w", err)
	}
	if conc.Valid {
		s := conc.String
		l.Concentracion = &s
	}
	if venc.Valid {
		s := venc.String
		l.Vencimiento = &s
	}
	return l, nil
}

func (r *LoteRepository) Create(ctx context.Context, q db.Querier, medicamentoID int64, concentracion *string, codigo string, vencimiento *string, cantidad int) (domain.Lote, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO lotes (medicamento_id, concentracion, codigo, vencimiento, cantidad, version)
		VALUES (?, ?, ?, ?, ?, 1)
	`, medicamentoID, nullableString(concentracion), codigo, nullableString(vencimiento), cantidad)
	if err != nil {
		if isForeignKeyConstraintErr(err) {
			return domain.Lote{}, domain.NewAppError(domain.ErrNotFound, "MED_NOT_FOUND", "El medicamento indicado no existe.")
		}
		if isCheckConstraintErr(err) {
			return domain.Lote{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_STOCK", "La cantidad inicial no puede ser negativa.")
		}
		return domain.Lote{}, fmt.Errorf("create lote: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Lote{}, fmt.Errorf("lote last insert id: %w", err)
	}
	return r.GetByID(ctx, q, id)
}

// ApplyStockDelta atomically updates cantidad only if the expected version matches and stock stays >= 0.
func (r *LoteRepository) ApplyStockDelta(ctx context.Context, q db.Querier, loteID int64, expectedVersion int, delta int) (bool, error) {
	res, err := q.ExecContext(ctx, `
		UPDATE lotes
		SET cantidad = cantidad + ?,
		    version = version + 1
		WHERE id = ?
		  AND version = ?
		  AND cantidad + ? >= 0
	`, delta, loteID, expectedVersion, delta)
	if err != nil {
		return false, fmt.Errorf("apply stock delta: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("apply stock delta rows affected: %w", err)
	}
	return n > 0, nil
}

func scanLoteWithUltimoSalida(rows *sql.Rows) (domain.Lote, error) {
	var l domain.Lote
	var conc, venc sql.NullString
	var ultimoSalida int
	if err := rows.Scan(&l.ID, &l.MedicamentoID, &conc, &l.Codigo, &venc, &l.Cantidad, &l.Version, &ultimoSalida); err != nil {
		return domain.Lote{}, fmt.Errorf("scan lote: %w", err)
	}
	if conc.Valid {
		s := conc.String
		l.Concentracion = &s
	}
	if venc.Valid {
		s := venc.String
		l.Vencimiento = &s
	}
	l.UltimoSalida = ultimoSalida == 1
	return l, nil
}
