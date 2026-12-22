// Package log initializes the default slog logger with tint or JSON output
// and injects request-scoped values from context.
//
// Importing the package installs the logger. Its level and format start from
// the LOG_LEVEL (default info) and LOG_FORMAT (default auto) process
// environment variables and can be updated with Configure or SetLevel once
// configuration is loaded.
package log

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/lmittmann/tint"
	"github.com/mattn/go-colorable"
	"github.com/mattn/go-isatty"
)

// Format selects how log records are serialized.
type Format string

const (
	// FormatAuto writes colorized text to a terminal and JSON otherwise.
	FormatAuto Format = "auto"
	// FormatText always writes human-readable text, with color on terminals.
	FormatText Format = "text"
	// FormatJSON always writes structured JSON records.
	FormatJSON Format = "json"
)

// String returns the format name.
func (f Format) String() string {
	return string(f)
}

// UnmarshalText implements encoding.TextUnmarshaler for configuration loading.
func (f *Format) UnmarshalText(text []byte) error {
	switch value := Format(strings.ToLower(strings.TrimSpace(string(text)))); value {
	case FormatAuto, FormatText, FormatJSON:
		*f = value

		return nil
	default:
		return fmt.Errorf("invalid log format %q, want auto, text, or json", text)
	}
}

type contextKey int

const (
	idempotencyKey contextKey = iota
	requestIDKey
)

// level is the minimum level of the default logger.
var level slog.LevelVar

func init() {
	// An unset or invalid LOG_LEVEL or LOG_FORMAT keeps the default;
	// configuration loading validates both values later.
	_ = level.UnmarshalText([]byte(os.Getenv("LOG_LEVEL")))

	format := FormatAuto
	_ = format.UnmarshalText([]byte(os.Getenv("LOG_FORMAT")))

	install(format)
}

// Configure sets the minimum level and output format of the default logger.
func Configure(l slog.Level, format Format) {
	level.Set(l)
	install(format)
}

// SetLevel changes the minimum level of the default logger.
func SetLevel(l slog.Level) {
	level.Set(l)
}

func install(format Format) {
	slog.SetDefault(slog.New(&ContextHandler{
		Handler: newHandler(os.Stdout, format),
	}))
}

func newHandler(w *os.File, format Format) slog.Handler {
	terminal := isatty.IsTerminal(w.Fd())

	if format == FormatJSON || (format == FormatAuto && !terminal) {
		return slog.NewJSONHandler(w, &slog.HandlerOptions{
			Level: &level,
		})
	}

	return tint.NewTextHandler(colorable.NewColorable(w), &tint.Options{
		TimeFormat: "Mon, Jan 2 2006, 3:04:05 pm MST",
		NoColor:    !terminal,
		Level:      &level,
	})
}

// WithIdempotencyKey returns a copy of ctx carrying the given idempotency key.
func WithIdempotencyKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, idempotencyKey, key)
}

// WithRequestID returns a copy of ctx carrying the given request ID.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

// RequestIDFromContext returns the request ID carried by ctx, or an empty
// string if none is set.
func RequestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)

	return id
}

// ContextHandler wraps an slog.Handler to add request-scoped values from
// the context to every record.
type ContextHandler struct {
	slog.Handler
}

// Handle adds the context's request ID and idempotency key to r, then
// passes it to the wrapped handler.
func (h *ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if key, ok := ctx.Value(idempotencyKey).(string); ok {
		r.AddAttrs(slog.String("idempotency_key", key))
	}

	if id, ok := ctx.Value(requestIDKey).(string); ok {
		r.AddAttrs(slog.String("request_id", id))
	}

	return h.Handler.Handle(ctx, r)
}

// WithAttrs returns a ContextHandler whose wrapped handler includes attrs,
// so loggers derived with slog.With keep adding context values.
func (h *ContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &ContextHandler{
		Handler: h.Handler.WithAttrs(attrs),
	}
}

// WithGroup returns a ContextHandler whose wrapped handler nests later
// attributes under name.
func (h *ContextHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	return &ContextHandler{
		Handler: h.Handler.WithGroup(name),
	}
}
