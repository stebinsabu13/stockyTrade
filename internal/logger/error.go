package logger

import (
	"errors"
	"net/http"
)

// Sentinel errors for domain and repository layers.
var (
	ErrNotFound            = errors.New("resource not found")
	ErrInvalidInput        = errors.New("invalid input")
	ErrIdempotencyConflict = errors.New("idempotency key reused with conflicting payload")
	ErrReplayExpired       = errors.New("request timestamp outside replay window")
	ErrPriceUnavailable    = errors.New("stock price unavailable")
)

// MapErrorToHTTP maps arbitrary errors to HTTP status codes and error codes.
func MapErrorToHTTP(err error) (int, string, string) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		return http.StatusBadRequest, "invalid_input", err.Error()
	case errors.Is(err, ErrReplayExpired):
		return http.StatusBadRequest, "replay_window_expired", err.Error()
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound, "not_found", err.Error()
	case errors.Is(err, ErrIdempotencyConflict):
		return http.StatusConflict, "idempotency_conflict", err.Error()
	case errors.Is(err, ErrPriceUnavailable):
		return http.StatusServiceUnavailable, "price_unavailable", err.Error()
	default:
		return http.StatusInternalServerError, "internal_error", "an internal error occurred"
	}
}
