package logger

import (
	"errors"
	"net/http"
)

// Sentinel errors for domain and repository layers.
var (
	ErrNotFound             = errors.New("resource not found")
	ErrInvalidInput         = errors.New("invalid input")
	ErrIdempotencyConflict  = errors.New("idempotency key reused with conflicting payload")
	ErrReplayExpired        = errors.New("request timestamp outside replay window")
	ErrStockNotActive       = errors.New("stock is not active for trading or rewards")
	ErrInsufficientHoldings = errors.New("insufficient user stock holdings for adjustment")
	ErrAdjustmentExceeded   = errors.New("adjustment shares exceed remaining reward shares")
	ErrPriceUnavailable     = errors.New("stock price unavailable")
	ErrCorporateActionState = errors.New("invalid state for corporate action")
)

// AppError wraps a domain error with an HTTP status code and machine-readable code.
type AppError struct {
	HTTPStatus int
	Code       string
	Message    string
	Err        error
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.Err
}

// NewAppError builds an AppError with explicit status, code, message, and wrapped cause.
func NewAppError(status int, code, message string, err error) *AppError {
	return &AppError{
		HTTPStatus: status,
		Code:       code,
		Message:    message,
		Err:        err,
	}
}

// MapErrorToHTTP maps arbitrary errors to HTTP status codes and error codes.
func MapErrorToHTTP(err error) (int, string, string) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.HTTPStatus, appErr.Code, appErr.Message
	}

	switch {
	case errors.Is(err, ErrInvalidInput):
		return http.StatusBadRequest, "invalid_input", err.Error()
	case errors.Is(err, ErrReplayExpired):
		return http.StatusBadRequest, "replay_window_expired", err.Error()
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound, "not_found", err.Error()
	case errors.Is(err, ErrIdempotencyConflict):
		return http.StatusConflict, "idempotency_conflict", err.Error()
	case errors.Is(err, ErrInsufficientHoldings), errors.Is(err, ErrAdjustmentExceeded):
		return http.StatusConflict, "invalid_adjustment", err.Error()
	case errors.Is(err, ErrStockNotActive), errors.Is(err, ErrCorporateActionState):
		return http.StatusUnprocessableEntity, "invalid_stock_state", err.Error()
	case errors.Is(err, ErrPriceUnavailable):
		return http.StatusServiceUnavailable, "price_unavailable", err.Error()
	default:
		return http.StatusInternalServerError, "internal_error", "an internal error occurred"
	}
}
