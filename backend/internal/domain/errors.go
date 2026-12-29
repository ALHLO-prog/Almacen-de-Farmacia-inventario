package domain

import "errors"

var (
	ErrInvalidInput      = errors.New("invalid input")
	ErrUnauthorized      = errors.New("unauthorized")
	ErrForbidden         = errors.New("forbidden")
	ErrNotFound          = errors.New("not found")
	ErrConflict          = errors.New("conflict")
	ErrVersionConflict   = errors.New("version conflict")
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrInvalidState      = errors.New("invalid state")
	ErrAccountPending    = errors.New("account pending approval")
	ErrAccountDisabled   = errors.New("account disabled")
	ErrRateLimited       = errors.New("rate limited")
)

// AppError wraps a sentinel error with a stable API error code and a user-facing message.
type AppError struct {
	Err     error
	Code    string
	Message string
}

func (e *AppError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Err.Error()
}

func (e *AppError) Unwrap() error {
	return e.Err
}

// NewAppError builds an AppError with the given sentinel, code, and message.
func NewAppError(sentinel error, code, message string) error {
	return &AppError{
		Err:     sentinel,
		Code:    code,
		Message: message,
	}
}
