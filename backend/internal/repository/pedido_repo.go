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

type PedidoRepository struct{}

func NewPedidoRepository() *PedidoRepository {
	return &PedidoRepository{}
}

const pedidoSelectBase = `
	SELECT p.id, p.usuario_id, p.medicamento_id, p.lote_id, p.cantidad, p.fecha, p.estado,
	       p.version, p.updated_at, m.nombre, u.nombre, l.codigo, l.cantidad, l.version
	FROM pedidos p
	JOIN medicamentos m ON p.medicamento_id = m.id
	JOIN usuarios u     ON p.usuario_id = u.ci
	JOIN lotes l        ON p.lote_id = l.id
`

func (r *PedidoRepository) List(ctx context.Context, q db.Querier, dia, estado string) ([]domain.Pedido, error) {
	var clauses []string
	var args []any

	if trimmedDia := strings.TrimSpace(dia); trimmedDia != "" {
		clauses = append(clauses, "p.fecha = ?")
		args = append(args, trimmedDia)
	}
	if trimmedEstado := strings.TrimSpace(estado); trimmedEstado != "" {
		clauses = append(clauses, "p.estado = ?")
		args = append(args, trimmedEstado)
	}

	query := pedidoSelectBase
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY p.fecha DESC, p.id DESC"

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list pedidos: %w", err)
	}
	defer rows.Close()

	result := make([]domain.Pedido, 0)
	for rows.Next() {
		var p domain.Pedido
		if err := rows.Scan(
			&p.ID, &p.UsuarioID, &p.MedicamentoID, &p.LoteID, &p.Cantidad, &p.Fecha, &p.Estado,
			&p.Version, &p.UpdatedAt, &p.NombreMedicamento, &p.NombreUsuario, &p.CodigoLote,
			&p.StockActual, &p.LoteVersion,
		); err != nil {
			return nil, fmt.Errorf("scan pedido: %w", err)
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func (r *PedidoRepository) GetByID(ctx context.Context, q db.Querier, id int64) (domain.Pedido, error) {
	var p domain.Pedido
	err := q.QueryRowContext(ctx, pedidoSelectBase+" WHERE p.id = ?", id).Scan(
		&p.ID, &p.UsuarioID, &p.MedicamentoID, &p.LoteID, &p.Cantidad, &p.Fecha, &p.Estado,
		&p.Version, &p.UpdatedAt, &p.NombreMedicamento, &p.NombreUsuario, &p.CodigoLote,
		&p.StockActual, &p.LoteVersion,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Pedido{}, domain.ErrNotFound
		}
		return domain.Pedido{}, fmt.Errorf("get pedido: %w", err)
	}
	return p, nil
}

func (r *PedidoRepository) Create(ctx context.Context, q db.Querier, usuarioID, medID, loteID int64, cantidad int, fecha, updatedAt string) (int64, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO pedidos (usuario_id, medicamento_id, lote_id, cantidad, fecha, estado, version, updated_at)
		VALUES (?, ?, ?, ?, ?, 'pendiente', 1, ?)
	`, usuarioID, medID, loteID, cantidad, fecha, updatedAt)
	if err != nil {
		return 0, fmt.Errorf("create pedido: %w", err)
	}
	return res.LastInsertId()
}

func (r *PedidoRepository) UpdateCantidad(ctx context.Context, q db.Querier, id int64, expectedVersion int, cantidad int, updatedAt string) (bool, error) {
	res, err := q.ExecContext(ctx, `
		UPDATE pedidos
		SET cantidad = ?,
		    version = version + 1,
		    updated_at = ?
		WHERE id = ?
		  AND estado = 'pendiente'
		  AND version = ?
	`, cantidad, updatedAt, id, expectedVersion)
	if err != nil {
		return false, fmt.Errorf("update pedido cantidad: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("update pedido cantidad rows affected: %w", err)
	}
	return n > 0, nil
}

func (r *PedidoRepository) TransitionEstado(ctx context.Context, q db.Querier, id int64, expectedVersion int, newEstado, updatedAt string) (bool, error) {
	res, err := q.ExecContext(ctx, `
		UPDATE pedidos
		SET estado = ?,
		    version = version + 1,
		    updated_at = ?
		WHERE id = ?
		  AND estado = 'pendiente'
		  AND version = ?
	`, newEstado, updatedAt, id, expectedVersion)
	if err != nil {
		return false, fmt.Errorf("transition pedido estado: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("transition pedido estado rows affected: %w", err)
	}
	return n > 0, nil
}
