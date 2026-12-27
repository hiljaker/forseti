package observability

import (
	"io"
	"log/slog"
)

const (
	ServiceAPI     = "forsetti-api"
	ServiceWorker  = "forsetti-worker"
	ServiceSeed    = "forsetti-seed"
	ServiceLoadgen = "forsetti-loadgen"
)

func NewLogger(w io.Writer, level slog.Level, service, env string) *slog.Logger {
	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return slog.New(handler).With("service", service, "env", env)
}
