package platform

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

var sensitiveKeyFragments = []string{
	"password",
	"secret",
	"token",
	"api_key",
	"apikey",
	"authorization",
	"cookie",
	"resume_bytes",
	"raw_resume",
	"file_bytes",
	"database_url",
	"dsn",
}

// NewLogger creates a structured slog.Logger with automatic secret and raw-resume redaction.
func NewLogger(level, appEnv string) *slog.Logger {
	return NewLoggerWithWriter(os.Stdout, level, appEnv)
}

// NewLoggerWithWriter creates a structured slog.Logger writing to w.
func NewLoggerWithWriter(w io.Writer, level, appEnv string) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}
	lvl := parseLevel(level)
	opts := &slog.HandlerOptions{
		Level:       lvl,
		ReplaceAttr: redactSensitiveAttr,
	}
	var handler slog.Handler
	if strings.EqualFold(appEnv, "development") {
		handler = slog.NewTextHandler(w, opts)
	} else {
		handler = slog.NewJSONHandler(w, opts)
	}
	return slog.New(handler)
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func redactSensitiveAttr(_ []string, a slog.Attr) slog.Attr {
	key := strings.ToLower(a.Key)
	for _, frag := range sensitiveKeyFragments {
		if strings.Contains(key, frag) {
			return slog.String(a.Key, "[REDACTED]")
		}
	}
	return a
}
