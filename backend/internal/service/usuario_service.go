package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
	"farmacia-inventario/backend/internal/events"
	"farmacia-inventario/backend/internal/repository"
)

type UsuarioService struct {
	db       *db.DB
	userRepo *repository.UsuarioRepository
	authRepo *repository.AuthRepository
	hub      *events.Hub
}

func NewUsuarioService(
	database *db.DB,
	userRepo *repository.UsuarioRepository,
	authRepo *repository.AuthRepository,
	hub *events.Hub,
) *UsuarioService {
	return &UsuarioService{
		db:       database,
		userRepo: userRepo,
		authRepo: authRepo,
		hub:      hub,
	}
}

type UpdateUsuarioInput struct {
	Cargo  *string `json:"cargo"`
	Activo *bool   `json:"activo"`
}

func (s *UsuarioService) List(ctx context.Context, actor domain.Usuario) ([]domain.Usuario, error) {
	if !domain.IsManagerRole(actor.Cargo) {
		return nil, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "No tienes permisos para listar usuarios.")
	}
	return s.userRepo.List(ctx, s.db.Read)
}

func (s *UsuarioService) GetByCI(ctx context.Context, actor domain.Usuario, ci int64) (domain.Usuario, error) {
	if ci <= 0 {
		return domain.Usuario{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_CI", "Cédula no válida.")
	}
	if !domain.IsManagerRole(actor.Cargo) && actor.CI != ci {
		return domain.Usuario{}, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "No tienes permisos para consultar este usuario.")
	}
	u, err := s.userRepo.GetByCI(ctx, s.db.Read, ci)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Usuario{}, domain.NewAppError(domain.ErrNotFound, "USER_NOT_FOUND", "Usuario no encontrado.")
		}
		return domain.Usuario{}, err
	}
	return u, nil
}

func (s *UsuarioService) Update(ctx context.Context, actor domain.Usuario, ci int64, input UpdateUsuarioInput) (domain.Usuario, error) {
	if actor.Cargo != domain.RoleJefeAlmacen {
		return domain.Usuario{}, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "Solo el jefe de almacén puede modificar usuarios.")
	}
	if ci <= 0 || (input.Cargo == nil && input.Activo == nil) {
		return domain.Usuario{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "Debes indicar al menos cargo o estado activo.")
	}

	var updated domain.Usuario
	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		current, err := s.userRepo.GetByCI(ctx, q, ci)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewAppError(domain.ErrNotFound, "USER_NOT_FOUND", "Usuario no encontrado.")
			}
			return err
		}

		newCargo := current.Cargo
		if input.Cargo != nil {
			c := strings.TrimSpace(*input.Cargo)
			if !domain.IsValidRole(c) {
				return domain.NewAppError(domain.ErrInvalidInput, "INVALID_ROLE", "Cargo de usuario no válido.")
			}
			newCargo = c
		}

		newActivo := current.Activo
		if input.Activo != nil {
			newActivo = *input.Activo
		}

		// Prevent locking out the last active jefe_almacen.
		if current.Cargo == domain.RoleJefeAlmacen && current.Activo && (newCargo != domain.RoleJefeAlmacen || !newActivo) {
			activeBosses, err := s.userRepo.CountActiveByRole(ctx, q, domain.RoleJefeAlmacen)
			if err != nil {
				return err
			}
			if activeBosses <= 1 {
				return domain.NewAppError(domain.ErrConflict, "LAST_ADMIN", "No puedes desactivar o degradar al último jefe de almacén activo.")
			}
		}

		ok, err := s.userRepo.UpdateRoleAndActive(ctx, q, ci, newCargo, newActivo)
		if err != nil {
			return err
		}
		if !ok {
			return domain.NewAppError(domain.ErrNotFound, "USER_NOT_FOUND", "Usuario no encontrado.")
		}

		if !newActivo {
			if err := s.authRepo.DeleteSessionsByUserCI(ctx, q, ci); err != nil {
				return err
			}
		}

		u, err := s.userRepo.GetByCI(ctx, q, ci)
		if err != nil {
			return err
		}

		changes := make([]string, 0, 2)
		if current.Cargo != newCargo {
			changes = append(changes, fmt.Sprintf("Cargo: %s → %s", current.Cargo, newCargo))
		}
		if current.Activo != newActivo {
			if newActivo {
				changes = append(changes, "Estado: Inactivo → Activo")
			} else {
				changes = append(changes, "Estado: Activo → Inactivo")
			}
		}
		if len(changes) > 0 {
			if err := repository.RecordAudit(
				ctx, q, actor,
				"usuario_actualizado", "usuario", fmt.Sprintf("%d", u.CI),
				fmt.Sprintf("%s (CI %d): %s", u.Nombre, u.CI, strings.Join(changes, "; ")),
			); err != nil {
				return err
			}
		}

		updated = u
		return nil
	})
	if err != nil {
		return domain.Usuario{}, err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventUsuariosUpdated, ci, true)
		s.hub.Publish(events.EventAuditUpdated, ci, true)
	}
	return updated, nil
}

// ResetPassword clears password_hash and revokes all sessions so the user sets a new password on next login.
func (s *UsuarioService) ResetPassword(ctx context.Context, actor domain.Usuario, ci int64) (domain.Usuario, error) {
	if actor.Cargo != domain.RoleJefeAlmacen {
		return domain.Usuario{}, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "Solo el jefe de almacén puede resetear contraseñas.")
	}
	if ci <= 0 {
		return domain.Usuario{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_CI", "Cédula no válida.")
	}

	var target domain.Usuario
	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		u, err := s.userRepo.GetByCI(ctx, q, ci)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewAppError(domain.ErrNotFound, "USER_NOT_FOUND", "Usuario no encontrado.")
			}
			return err
		}
		if !u.Activo {
			return domain.NewAppError(domain.ErrConflict, "ACCOUNT_DISABLED", "Reactiva la cuenta antes de resetear su contraseña.")
		}
		if _, err := s.userRepo.ClearPassword(ctx, q, ci); err != nil {
			return err
		}
		if err := s.authRepo.DeleteSessionsByUserCI(ctx, q, ci); err != nil {
			return err
		}
		if err := repository.RecordAudit(
			ctx, q, actor,
			"password_reseteado", "usuario", fmt.Sprintf("%d", u.CI),
			fmt.Sprintf("Reseteó la contraseña de %s (CI %d)", u.Nombre, u.CI),
		); err != nil {
			return err
		}
		target = u
		return nil
	})
	if err != nil {
		return domain.Usuario{}, err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventUsuariosUpdated, ci, true)
		s.hub.Publish(events.EventAuditUpdated, ci, true)
	}
	return target, nil
}
