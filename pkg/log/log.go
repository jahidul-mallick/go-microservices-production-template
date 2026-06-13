// Package log provides structured, context-aware logging built on log/slog.
//
//   - JSON in production, human-friendly text in dev (LOG_FORMAT).
//   - A logger is carried on the context so handlers/use-cases enrich it with
//     request-scoped fields (request_id, user_id) without threading args.
//   - Trace correlation: when a span is recording, trace_id/span_id are added
//     to every record automatically (the traceHandler below). This is what makes
//     "logs ↔ traces" navigation work in Grafana/Loki + Tempo/Jaeger.
package log

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"go.opentelemetry.io/otel/trace"
)

type ctxKey struct{}

// Config controls logger construction.
type Config struct {
	Level   string // debug|info|warn|error
	Format  string // json|text
	Service string
	Version string
	Env     string
}

// New builds the root logger and installs it as slog's default.
func New(cfg Config) *slog.Logger {
	var level slog.Level
	switch strings.ToLower(cfg.Level) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{
		Level:     level,
		AddSource: level == slog.LevelDebug,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			// Normalise the timestamp key to ECS-ish "ts".
			if a.Key == slog.TimeKey {
				a.Key = "ts"
			}
			return a
		},
	}

	var base slog.Handler
	if strings.ToLower(cfg.Format) == "text" {
		base = slog.NewTextHandler(os.Stdout, opts)
	} else {
		base = slog.NewJSONHandler(os.Stdout, opts)
	}

	// Wrap with trace correlation, then attach static service fields.
	h := &traceHandler{Handler: base}
	logger := slog.New(h).With(
		slog.String("service", cfg.Service),
		slog.String("version", cfg.Version),
		slog.String("env", cfg.Env),
	)
	slog.SetDefault(logger)
	return logger
}

// WithContext returns a copy of ctx carrying the logger.
func WithContext(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

// FromContext returns the context's logger, or slog's default.
func FromContext(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(ctxKey{}).(*slog.Logger); ok && l != nil {
		return l
	}
	return slog.Default()
}

// With adds fields to the context's logger and returns the new context+logger.
func With(ctx context.Context, args ...any) (context.Context, *slog.Logger) {
	l := FromContext(ctx).With(args...)
	return WithContext(ctx, l), l
}

// traceHandler injects OpenTelemetry trace/span IDs into every record so logs
// and traces are joinable. It delegates everything else to the wrapped handler.
type traceHandler struct{ slog.Handler }

func (h *traceHandler) Handle(ctx context.Context, r slog.Record) error {
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		r.AddAttrs(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}
	return h.Handler.Handle(ctx, r)
}

func (h *traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &traceHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *traceHandler) WithGroup(name string) slog.Handler {
	return &traceHandler{Handler: h.Handler.WithGroup(name)}
}
