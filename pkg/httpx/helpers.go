package httpx

import (
	"log/slog"
	"time"
)

// levelForStatus maps an HTTP status to a log level so 5xx are errors, 4xx are
// warnings, and everything else is info — keeps log-based alerting sane.
func levelForStatus(status int) slog.Level {
	switch {
	case status >= 500:
		return slog.LevelError
	case status >= 400:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}

// Thin slog.Attr constructors to keep middleware call sites compact.
func attrInt(k string, v int) slog.Attr           { return slog.Int(k, v) }
func attrStr(k, v string) slog.Attr               { return slog.String(k, v) }
func attrDur(k string, v time.Duration) slog.Attr { return slog.Duration(k, v) }
func attrAny(k string, v any) slog.Attr           { return slog.Any(k, v) }
