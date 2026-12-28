package domain

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound     = errors.New("resource not found")
	ErrConflict     = errors.New("resource conflict")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrValidation   = errors.New("validation error")
)

// ValidationError carries a user-facing validation message and optional details.
type ValidationError struct {
	Message string
	Details map[string]string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func (e *ValidationError) Unwrap() error {
	return ErrValidation
}

func NewValidationError(msg string, details map[string]string) error {
	return &ValidationError{Message: msg, Details: details}
}

// ConflictError carries optional current server state for optimistic locking (409 Conflict).
type ConflictError struct {
	Code    string
	Message string
	Current any
}

func (e *ConflictError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("conflict: %s", e.Code)
}

func (e *ConflictError) Unwrap() error {
	return ErrConflict
}

func NewConflictError(code, msg string, current any) error {
	return &ConflictError{Code: code, Message: msg, Current: current}
}
