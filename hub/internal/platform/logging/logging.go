package logging

import (
	"log/slog"
	"os"
)

func New(level string, jsonOutput bool) *slog.Logger {
	logLevel, ok := parseLevel(level)
	handler := newHandler(logLevel, jsonOutput)
	logger := slog.New(handler)
	if !ok {
		logger.Warn("invalid log level, falling back to info", "requested_level", level, "fallback", "info")
	}
	return logger
}

func parseLevel(level string) (slog.Level, bool) {
	switch level {
	case "debug":
		return slog.LevelDebug, true
	case "info":
		return slog.LevelInfo, true
	case "warn":
		return slog.LevelWarn, true
	case "error":
		return slog.LevelError, true
	default:
		return slog.LevelInfo, false
	}
}

func newHandler(level slog.Level, jsonOutput bool) slog.Handler {
	options := &slog.HandlerOptions{Level: level}
	if jsonOutput {
		return slog.NewJSONHandler(os.Stderr, options)
	}
	return slog.NewTextHandler(os.Stderr, options)
}
