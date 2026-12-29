package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
)

type AuthRepository struct{}

func NewAuthRepository() *AuthRepository {
	return &AuthRepository{}
}

func (r *AuthRepository) CreateSolicitud(ctx context.Context, q db.Querier, nombre string, ci int64) (domain.SolicitudRegistro, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO solicitud_registro (nombre, ci)
		VALUES (?, ?)
	`, nombre, ci)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return domain.SolicitudRegistro{}, domain.NewAppError(domain.ErrConflict, "REQUEST_EXISTS", "Ya existe una solicitud pendiente con esta cédula.")
		}
		return domain.SolicitudRegistro{}, fmt.Errorf("create solicitud: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.SolicitudRegistro{}, fmt.Errorf("solicitud last insert id: %w", err)
	}
	return r.GetSolicitudByID(ctx, q, id)
}

func (r *AuthRepository) GetSolicitudByID(ctx context.Context, q db.Querier, id int64) (domain.SolicitudRegistro, error) {
	var s domain.SolicitudRegistro
	err := q.QueryRowContext(ctx, `
		SELECT id, nombre, ci, created_at
		FROM solicitud_registro
		WHERE id = ?
	`, id).Scan(&s.ID, &s.Nombre, &s.CI, &s.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.SolicitudRegistro{}, domain.ErrNotFound
		}
		return domain.SolicitudRegistro{}, fmt.Errorf("get solicitud by id: %w", err)
	}
	return s, nil
}

func (r *AuthRepository) GetSolicitudByCI(ctx context.Context, q db.Querier, ci int64) (domain.SolicitudRegistro, error) {
	var s domain.SolicitudRegistro
	err := q.QueryRowContext(ctx, `
		SELECT id, nombre, ci, created_at
		FROM solicitud_registro
		WHERE ci = ?
	`, ci).Scan(&s.ID, &s.Nombre, &s.CI, &s.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.SolicitudRegistro{}, domain.ErrNotFound
		}
		return domain.SolicitudRegistro{}, fmt.Errorf("get solicitud by ci: %w", err)
	}
	return s, nil
}

func (r *AuthRepository) ListSolicitudes(ctx context.Context, q db.Querier) ([]domain.SolicitudRegistro, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, nombre, ci, created_at
		FROM solicitud_registro
		ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list solicitudes: %w", err)
	}
	defer rows.Close()

	result := make([]domain.SolicitudRegistro, 0)
	for rows.Next() {
		var s domain.SolicitudRegistro
		if err := rows.Scan(&s.ID, &s.Nombre, &s.CI, &s.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan solicitud: %w", err)
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

func (r *AuthRepository) DeleteSolicitudByCI(ctx context.Context, q db.Querier, ci int64) (bool, error) {
	res, err := q.ExecContext(ctx, `DELETE FROM solicitud_registro WHERE ci = ?`, ci)
	if err != nil {
		return false, fmt.Errorf("delete solicitud: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("delete solicitud rows affected: %w", err)
	}
	return n > 0, nil
}

func (r *AuthRepository) CreateSession(ctx context.Context, q db.Querier, s domain.Sesion) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO sesiones (token_hash, usuario_ci, created_at, last_seen_at, expires_at)
		VALUES (?, ?, ?, ?, ?)
	`, s.TokenHash, s.UsuarioCI, s.CreatedAt, s.LastSeenAt, s.ExpiresAt)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (r *AuthRepository) GetSessionByHash(ctx context.Context, q db.Querier, tokenHash string) (domain.Sesion, error) {
	var s domain.Sesion
	err := q.QueryRowContext(ctx, `
		SELECT token_hash, usuario_ci, created_at, last_seen_at, expires_at
		FROM sesiones
		WHERE token_hash = ?
	`, tokenHash).Scan(&s.TokenHash, &s.UsuarioCI, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Sesion{}, domain.ErrNotFound
		}
		return domain.Sesion{}, fmt.Errorf("get session: %w", err)
	}
	return s, nil
}

func (r *AuthRepository) TouchSession(ctx context.Context, q db.Querier, tokenHash, lastSeenAt, expiresAt string) error {
	_, err := q.ExecContext(ctx, `
		UPDATE sesiones
		SET last_seen_at = ?, expires_at = ?
		WHERE token_hash = ?
	`, lastSeenAt, expiresAt, tokenHash)
	if err != nil {
		return fmt.Errorf("touch session: %w", err)
	}
	return nil
}

func (r *AuthRepository) DeleteSession(ctx context.Context, q db.Querier, tokenHash string) error {
	_, err := q.ExecContext(ctx, `DELETE FROM sesiones WHERE token_hash = ?`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (r *AuthRepository) DeleteSessionsByUserCI(ctx context.Context, q db.Querier, ci int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM sesiones WHERE usuario_ci = ?`, ci)
	if err != nil {
		return fmt.Errorf("delete user sessions: %w", err)
	}
	return nil
}

func (r *AuthRepository) DeleteExpiredSessions(ctx context.Context, q db.Querier, nowISO string) (int64, error) {
	res, err := q.ExecContext(ctx, `DELETE FROM sesiones WHERE expires_at <= ?`, nowISO)
	if err != nil {
		return 0, fmt.Errorf("delete expired sessions: %w", err)
	}
	return res.RowsAffected()
}
