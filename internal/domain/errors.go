package domain

import "errors"

var (
	ErrNotFound               = errors.New("resource not found")
	ErrConflict               = errors.New("resource conflict")
	ErrInvalidInput           = errors.New("invalid input")
	ErrInvalidStateTransition = errors.New("invalid application state transition")
	ErrUnauthorized           = errors.New("unauthorized")
	ErrForbidden              = errors.New("forbidden")
	ErrRateLimited            = errors.New("rate limited")
	ErrPolicyBlocked          = errors.New("blocked by authorization policy")
	ErrExternalSource         = errors.New("external source error")
	ErrInternal               = errors.New("internal error")
)
