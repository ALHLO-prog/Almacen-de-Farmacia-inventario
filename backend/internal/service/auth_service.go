package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/domain"
	"farmacia-inventario/backend/internal/events"
	"farmacia-inventario/backend/internal/repository"
)

const (
	minPasswordLen = 8
	maxPasswordLen = 72 // bcrypt input limit
	bcryptCost     = 10
)

type AuthService struct {
	db           *db.DB
	authRepo     *repository.AuthRepository
	userRepo     *repository.UsuarioRepository
	hub          *events.Hub
	sessionTTL   time.Duration
	refreshAfter time.Duration
	nowFn        func() time.Time
}

func NewAuthService(
	database *db.DB,
	authRepo *repository.AuthRepository,
	userRepo *repository.UsuarioRepository,
	hub *events.Hub,
	sessionTTL time.Duration,
	refreshAfter time.Duration,
) *AuthService {
	return &AuthService{
		db:           database,
		authRepo:     authRepo,
		userRepo:     userRepo,
		hub:          hub,
		sessionTTL:   sessionTTL,
		refreshAfter: refreshAfter,
		nowFn:        func() time.Time { return time.Now().UTC() },
	}
}

type LoginStartResult struct {
	Status string `json:"status"`
}

type AuthSessionResult struct {
	Usuario   domain.Usuario
	Token     string
	ExpiresAt time.Time
}

type AuthenticatedContext struct {
	Usuario          domain.Usuario
	RefreshedExpires *time.Time
}

func (s *AuthService) RequestAccount(ctx context.Context, nombre string, ci int64) (domain.SolicitudRegistro, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" || ci <= 0 {
		return domain.SolicitudRegistro{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "Nombre y cédula válida son obligatorios.")
	}

	var created domain.SolicitudRegistro
	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		if _, err := s.userRepo.GetByCI(ctx, q, ci); err == nil {
			return domain.NewAppError(domain.ErrConflict, "USER_EXISTS", "Ya existe un usuario registrado con esta cédula.")
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}

		sol, err := s.authRepo.CreateSolicitud(ctx, q, nombre, ci)
		if err != nil {
			return err
		}
		created = sol
		return nil
	})
	if err != nil {
		return domain.SolicitudRegistro{}, err
	}

	if s.hub != nil {
		msg := fmt.Sprintf("Nueva solicitud de registro: %s (CI: %d)", created.Nombre, created.CI)
		s.hub.PublishMessage(events.EventSolicitudCreated, created.ID, msg, true)
		s.hub.Publish(events.EventSolicitudesUpdated, created.ID, true)
	}
	return created, nil
}

func (s *AuthService) ListRequests(ctx context.Context, actor domain.Usuario) ([]domain.SolicitudRegistro, error) {
	if !domain.IsManagerRole(actor.Cargo) {
		return nil, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "No tienes permisos para ver solicitudes.")
	}
	return s.authRepo.ListSolicitudes(ctx, s.db.Read)
}

func (s *AuthService) ApproveRequest(ctx context.Context, actor domain.Usuario, ci int64, cargo string) (domain.Usuario, error) {
	if !domain.IsManagerRole(actor.Cargo) {
		return domain.Usuario{}, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "No tienes permisos para aprobar solicitudes.")
	}
	cargo = strings.TrimSpace(cargo)
	if ci <= 0 || !domain.IsValidRole(cargo) {
		return domain.Usuario{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "Cédula o cargo no válido.")
	}
	if actor.Cargo == domain.RoleAsistente && cargo == domain.RoleJefeAlmacen {
		return domain.Usuario{}, domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "Solo el jefe de almacén puede asignar el cargo jefe_almacen.")
	}

	var created domain.Usuario
	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		if _, err := s.userRepo.GetByCI(ctx, q, ci); err == nil {
			return domain.NewAppError(domain.ErrConflict, "USER_EXISTS", "Ya existe un usuario con esta cédula.")
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}

		sol, err := s.authRepo.GetSolicitudByCI(ctx, q, ci)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewAppError(domain.ErrNotFound, "REQUEST_NOT_FOUND", "La solicitud no existe.")
			}
			return err
		}

		if err := s.userRepo.Create(ctx, q, sol.CI, sol.Nombre, cargo); err != nil {
			return err
		}
		if _, err := s.authRepo.DeleteSolicitudByCI(ctx, q, sol.CI); err != nil {
			return err
		}
		u, err := s.userRepo.GetByCI(ctx, q, sol.CI)
		if err != nil {
			return err
		}
		if err := repository.RecordAudit(
			ctx, q, actor,
			"usuario_aprobado", "usuario", fmt.Sprintf("%d", u.CI),
			fmt.Sprintf("Aprobó a %s (CI %d) con cargo %s", u.Nombre, u.CI, u.Cargo),
		); err != nil {
			return err
		}
		created = u
		return nil
	})
	if err != nil {
		return domain.Usuario{}, err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventSolicitudesUpdated, ci, true)
		s.hub.Publish(events.EventUsuariosUpdated, ci, true)
		s.hub.Publish(events.EventAuditUpdated, ci, true)
	}
	return created, nil
}

func (s *AuthService) RejectRequest(ctx context.Context, actor domain.Usuario, ci int64) error {
	if !domain.IsManagerRole(actor.Cargo) {
		return domain.NewAppError(domain.ErrForbidden, "FORBIDDEN", "No tienes permisos para rechazar solicitudes.")
	}
	if ci <= 0 {
		return domain.NewAppError(domain.ErrInvalidInput, "INVALID_CI", "Cédula no válida.")
	}

	err := s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		sol, solErr := s.authRepo.GetSolicitudByCI(ctx, q, ci)
		if solErr != nil {
			if errors.Is(solErr, domain.ErrNotFound) {
				return domain.NewAppError(domain.ErrNotFound, "REQUEST_NOT_FOUND", "La solicitud no existe.")
			}
			return solErr
		}
		deleted, err := s.authRepo.DeleteSolicitudByCI(ctx, q, ci)
		if err != nil {
			return err
		}
		if !deleted {
			return domain.NewAppError(domain.ErrNotFound, "REQUEST_NOT_FOUND", "La solicitud no existe.")
		}
		return repository.RecordAudit(
			ctx, q, actor,
			"solicitud_rechazada", "solicitud", fmt.Sprintf("%d", ci),
			fmt.Sprintf("Rechazó la solicitud de registro de %s (CI %d)", sol.Nombre, ci),
		)
	})
	if err != nil {
		return err
	}

	if s.hub != nil {
		s.hub.Publish(events.EventSolicitudesUpdated, ci, true)
		s.hub.Publish(events.EventAuditUpdated, ci, true)
	}
	return nil
}

func (s *AuthService) LoginStart(ctx context.Context, ci int64) (LoginStartResult, error) {
	if ci <= 0 {
		return LoginStartResult{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_CI", "Ingresa una cédula válida.")
	}

	u, err := s.userRepo.GetAuthByCI(ctx, s.db.Read, ci)
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			return LoginStartResult{}, err
		}
		if _, solErr := s.authRepo.GetSolicitudByCI(ctx, s.db.Read, ci); solErr == nil {
			return LoginStartResult{}, domain.NewAppError(domain.ErrAccountPending, "ACCOUNT_PENDING", "Tu solicitud de registro aún está pendiente de aprobación.")
		} else if !errors.Is(solErr, domain.ErrNotFound) {
			return LoginStartResult{}, solErr
		}
		return LoginStartResult{}, domain.NewAppError(domain.ErrNotFound, "USER_NOT_FOUND", "No existe una cuenta asociada a esta cédula.")
	}

	if !u.Activo {
		return LoginStartResult{}, domain.NewAppError(domain.ErrAccountDisabled, "ACCOUNT_DISABLED", "Esta cuenta ha sido deshabilitada. Contacta al jefe de almacén.")
	}

	if u.PasswordHash == nil {
		return LoginStartResult{Status: "needs_password_setup"}, nil
	}
	return LoginStartResult{Status: "needs_password"}, nil
}

func (s *AuthService) SetupPassword(ctx context.Context, ci int64, password string) (AuthSessionResult, error) {
	if ci <= 0 {
		return AuthSessionResult{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_CI", "Cédula no válida.")
	}
	if err := validatePassword(password); err != nil {
		return AuthSessionResult{}, err
	}

	hashBytes, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return AuthSessionResult{}, fmt.Errorf("hash password: %w", err)
	}

	var result AuthSessionResult
	err = s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		updated, err := s.userRepo.SetPasswordIfUnset(ctx, q, ci, string(hashBytes))
		if err != nil {
			return err
		}
		if !updated {
			u, getErr := s.userRepo.GetAuthByCI(ctx, q, ci)
			if errors.Is(getErr, domain.ErrNotFound) {
				return domain.NewAppError(domain.ErrNotFound, "USER_NOT_FOUND", "Usuario no encontrado.")
			}
			if getErr != nil {
				return getErr
			}
			if !u.Activo {
				return domain.NewAppError(domain.ErrAccountDisabled, "ACCOUNT_DISABLED", "Esta cuenta ha sido deshabilitada.")
			}
			return domain.NewAppError(domain.ErrConflict, "PASSWORD_ALREADY_SET", "Esta cuenta ya tiene una contraseña configurada.")
		}

		u, err := s.userRepo.GetByCI(ctx, q, ci)
		if err != nil {
			return err
		}
		tok, exp, err := s.issueSession(ctx, q, u.CI)
		if err != nil {
			return err
		}
		result = AuthSessionResult{
			Usuario:   u,
			Token:     tok,
			ExpiresAt: exp,
		}
		return nil
	})
	if err != nil {
		return AuthSessionResult{}, err
	}
	return result, nil
}

func (s *AuthService) Login(ctx context.Context, ci int64, password string) (AuthSessionResult, error) {
	if ci <= 0 || password == "" {
		return AuthSessionResult{}, domain.NewAppError(domain.ErrInvalidInput, "INVALID_INPUT", "Cédula y contraseña son obligatorias.")
	}

	u, err := s.userRepo.GetAuthByCI(ctx, s.db.Read, ci)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return AuthSessionResult{}, domain.NewAppError(domain.ErrUnauthorized, "INVALID_CREDENTIALS", "Cédula o contraseña incorrectas.")
		}
		return AuthSessionResult{}, err
	}
	if !u.Activo {
		return AuthSessionResult{}, domain.NewAppError(domain.ErrAccountDisabled, "ACCOUNT_DISABLED", "Esta cuenta ha sido deshabilitada.")
	}
	if u.PasswordHash == nil {
		return AuthSessionResult{}, domain.NewAppError(domain.ErrConflict, "PASSWORD_SETUP_REQUIRED", "Debes crear una contraseña antes de iniciar sesión.")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte(password)); err != nil {
		return AuthSessionResult{}, domain.NewAppError(domain.ErrUnauthorized, "INVALID_CREDENTIALS", "Cédula o contraseña incorrectas.")
	}

	var result AuthSessionResult
	err = s.db.WithTxImmediate(ctx, func(q db.Querier) error {
		tok, exp, err := s.issueSession(ctx, q, u.CI)
		if err != nil {
			return err
		}
		result = AuthSessionResult{
			Usuario:   u.Usuario,
			Token:     tok,
			ExpiresAt: exp,
		}
		return nil
	})
	if err != nil {
		return AuthSessionResult{}, err
	}
	return result, nil
}

func (s *AuthService) AuthenticateSession(ctx context.Context, rawToken string) (AuthenticatedContext, error) {
	if strings.TrimSpace(rawToken) == "" {
		return AuthenticatedContext{}, domain.ErrUnauthorized
	}
	tokenHash := hashSessionToken(rawToken)
	sess, err := s.authRepo.GetSessionByHash(ctx, s.db.Read, tokenHash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return AuthenticatedContext{}, domain.ErrUnauthorized
		}
		return AuthenticatedContext{}, err
	}

	now := s.nowFn()
	expiresAt, err := time.Parse(time.RFC3339, sess.ExpiresAt)
	if err != nil || !expiresAt.After(now) {
		_ = s.authRepo.DeleteSession(ctx, s.db.Write, tokenHash)
		return AuthenticatedContext{}, domain.ErrUnauthorized
	}

	u, err := s.userRepo.GetByCI(ctx, s.db.Read, sess.UsuarioCI)
	if err != nil || !u.Activo {
		_ = s.authRepo.DeleteSession(ctx, s.db.Write, tokenHash)
		return AuthenticatedContext{}, domain.ErrUnauthorized
	}

	var refreshed *time.Time
	lastSeen, parseErr := time.Parse(time.RFC3339, sess.LastSeenAt)
	if parseErr != nil || now.Sub(lastSeen) >= s.refreshAfter {
		newExp := now.Add(s.sessionTTL)
		if err := s.authRepo.TouchSession(ctx, s.db.Write, tokenHash, now.Format(time.RFC3339), newExp.Format(time.RFC3339)); err == nil {
			refreshed = &newExp
		}
	}

	return AuthenticatedContext{
		Usuario:          u,
		RefreshedExpires: refreshed,
	}, nil
}

func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	return s.authRepo.DeleteSession(ctx, s.db.Write, hashSessionToken(rawToken))
}

func (s *AuthService) CleanupExpiredSessions(ctx context.Context) (int64, error) {
	return s.authRepo.DeleteExpiredSessions(ctx, s.db.Write, s.nowFn().Format(time.RFC3339))
}

func (s *AuthService) issueSession(ctx context.Context, q db.Querier, userCI int64) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := s.nowFn()
	expiresAt := now.Add(s.sessionTTL)

	err := s.authRepo.CreateSession(ctx, q, domain.Sesion{
		TokenHash:  hashSessionToken(token),
		UsuarioCI:  userCI,
		CreatedAt:  now.Format(time.RFC3339),
		LastSeenAt: now.Format(time.RFC3339),
		ExpiresAt:  expiresAt.Format(time.RFC3339),
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, nil
}

func hashSessionToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

func validatePassword(password string) error {
	if len(password) < minPasswordLen {
		return domain.NewAppError(domain.ErrInvalidInput, "WEAK_PASSWORD", fmt.Sprintf("La contraseña debe tener al menos %d caracteres.", minPasswordLen))
	}
	if len(password) > maxPasswordLen {
		return domain.NewAppError(domain.ErrInvalidInput, "PASSWORD_TOO_LONG", "La contraseña no puede superar los 72 bytes.")
	}
	return nil
}
