package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
)

type UsuarioRepository struct{}

func NewUsuarioRepository() *UsuarioRepository {
	return &UsuarioRepository{}
}

func (r *UsuarioRepository) GetByCI(ctx context.Context, q db.Querier, ci int64) (domain.Usuario, error) {
	var u domain.Usuario
	var activo int
	err := q.QueryRowContext(ctx, `
		SELECT ci, nombre, cargo, activo, created_at
		FROM usuarios
		WHERE ci = ?
	`, ci).Scan(&u.CI, &u.Nombre, &u.Cargo, &activo, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Usuario{}, domain.ErrNotFound
		}
		return domain.Usuario{}, fmt.Errorf("get usuario by ci: %w", err)
	}
	u.Activo = activo == 1
	return u, nil
}

func (r *UsuarioRepository) GetAuthByCI(ctx context.Context, q db.Querier, ci int64) (domain.UsuarioAuth, error) {
	var u domain.UsuarioAuth
	var activo int
	var passHash sql.NullString
	err := q.QueryRowContext(ctx, `
		SELECT ci, nombre, cargo, activo, created_at, password_hash
		FROM usuarios
		WHERE ci = ?
	`, ci).Scan(&u.CI, &u.Nombre, &u.Cargo, &activo, &u.CreatedAt, &passHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.UsuarioAuth{}, domain.ErrNotFound
		}
		return domain.UsuarioAuth{}, fmt.Errorf("get auth usuario by ci: %w", err)
	}
	u.Activo = activo == 1
	if passHash.Valid {
		hash := passHash.String
		u.PasswordHash = &hash
	}
	return u, nil
}

func (r *UsuarioRepository) List(ctx context.Context, q db.Querier) ([]domain.Usuario, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT ci, nombre, cargo, activo, created_at
		FROM usuarios
		ORDER BY activo DESC, nombre ASC, ci ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list usuarios: %w", err)
	}
	defer rows.Close()

	result := make([]domain.Usuario, 0)
	for rows.Next() {
		var u domain.Usuario
		var activo int
		if err := rows.Scan(&u.CI, &u.Nombre, &u.Cargo, &activo, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan usuario: %w", err)
		}
		u.Activo = activo == 1
		result = append(result, u)
	}
	return result, rows.Err()
}

func (r *UsuarioRepository) Create(ctx context.Context, q db.Querier, ci int64, nombre, cargo string) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO usuarios (ci, nombre, cargo, password_hash, activo)
		VALUES (?, ?, ?, NULL, 1)
	`, ci, nombre, cargo)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return domain.NewAppError(domain.ErrConflict, "USER_EXISTS", "Ya existe un usuario con esta cédula.")
		}
		if isCheckConstraintErr(err) {
			return domain.NewAppError(domain.ErrInvalidInput, "INVALID_ROLE", "Cargo de usuario no válido.")
		}
		return fmt.Errorf("create usuario: %w", err)
	}
	return nil
}

func (r *UsuarioRepository) SetPasswordIfUnset(ctx context.Context, q db.Querier, ci int64, passwordHash string) (bool, error) {
	res, err := q.ExecContext(ctx, `
		UPDATE usuarios
		SET password_hash = ?
		WHERE ci = ? AND password_hash IS NULL AND activo = 1
	`, passwordHash, ci)
	if err != nil {
		return false, fmt.Errorf("set password if unset: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("set password rows affected: %w", err)
	}
	return n > 0, nil
}

func (r *UsuarioRepository) ClearPassword(ctx context.Context, q db.Querier, ci int64) (bool, error) {
	res, err := q.ExecContext(ctx, `
		UPDATE usuarios
		SET password_hash = NULL
		WHERE ci = ?
	`, ci)
	if err != nil {
		return false, fmt.Errorf("clear password: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("clear password rows affected: %w", err)
	}
	return n > 0, nil
}

func (r *UsuarioRepository) UpdateRoleAndActive(ctx context.Context, q db.Querier, ci int64, cargo string, activo bool) (bool, error) {
	res, err := q.ExecContext(ctx, `
		UPDATE usuarios
		SET cargo = ?, activo = ?
		WHERE ci = ?
	`, cargo, boolToInt(activo), ci)
	if err != nil {
		if isCheckConstraintErr(err) {
			return false, domain.NewAppError(domain.ErrInvalidInput, "INVALID_ROLE", "Cargo de usuario no válido.")
		}
		return false, fmt.Errorf("update usuario: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("update usuario rows affected: %w", err)
	}
	return n > 0, nil
}

func (r *UsuarioRepository) CountActiveByRole(ctx context.Context, q db.Querier, role string) (int, error) {
	var count int
	err := q.QueryRowContext(ctx, `
		SELECT COUNT(1)
		FROM usuarios
		WHERE cargo = ? AND activo = 1
	`, role).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count active by role: %w", err)
	}
	return count, nil
}
