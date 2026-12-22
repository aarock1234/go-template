// Package respond provides JSON request decoding and response helpers for
// HTTP handlers.
package respond

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/aarock1234/go-template/pkg/apperr"
)

// DefaultMaxBodyBytes is the default maximum size accepted by Decode.
const DefaultMaxBodyBytes int64 = 1 << 20

// internalError is written when a response body cannot be encoded.
var internalError = []byte(`{"error":"internal error","status":500}` + "\n")

// errorResponse is the payload shape used by Error.
type errorResponse struct {
	Error  string `json:"error"`
	Status int    `json:"status"`
}

// Decode reads a single JSON value from r.Body into a T, rejecting bodies
// larger than DefaultMaxBodyBytes, unknown fields, and trailing data.
// Failures are returned as *apperr.Error with a 400 or 413 status code.
func Decode[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	return DecodeLimit[T](w, r, DefaultMaxBodyBytes)
}

// DecodeLimit reads a single JSON value from r.Body into a T, rejecting
// bodies larger than maxBytes, unknown fields, and trailing data. Failures
// are returned as *apperr.Error with a 400 or 413 status code.
func DecodeLimit[T any](w http.ResponseWriter, r *http.Request, maxBytes int64) (T, error) {
	var zero T
	if maxBytes < 1 {
		return zero, errors.New("respond: max body bytes must be at least 1")
	}

	body := http.MaxBytesReader(w, r.Body, maxBytes)
	defer func() { _ = body.Close() }()

	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()

	var value T
	if err := dec.Decode(&value); err != nil {
		return zero, decodeError(err)
	}

	// Ensure the body contains no trailing tokens after the JSON value.
	var trailing struct{}
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err != nil {
			return zero, decodeError(err)
		}

		return zero, apperr.New(http.StatusBadRequest, "request body must contain a single JSON value", nil)
	}

	return value, nil
}

// decodeError maps a JSON or body-limit error to an HTTP-facing *apperr.Error.
func decodeError(err error) error {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return apperr.New(http.StatusRequestEntityTooLarge, "request body too large", err)
	}

	if errors.Is(err, io.EOF) {
		return apperr.New(http.StatusBadRequest, "request body is required", err)
	}

	return apperr.New(http.StatusBadRequest, "invalid JSON body", err)
}

// JSON writes data as a JSON response with the given status code. The body
// is encoded before anything is written, so an encoding failure produces a
// 500 error instead of a truncated response.
func JSON[T any](ctx context.Context, w http.ResponseWriter, status int, data T) {
	body, err := json.Marshal(data)
	if err != nil {
		slog.ErrorContext(ctx, "encode response", slog.Any("error", err))

		status = http.StatusInternalServerError
		body = internalError
	} else {
		body = append(body, '\n')
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_, _ = w.Write(body)
}

// Error writes a JSON error response with the given status code and message.
func Error(ctx context.Context, w http.ResponseWriter, status int, message string) {
	JSON(ctx, w, status, errorResponse{
		Error:  message,
		Status: status,
	})
}

// NoContent writes a 204 No Content response with no body.
func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}
