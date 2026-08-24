// Package observability содержит общую настройку структурированных логов Runsom.
package observability

import (
	"io"
	"log/slog"
)

// NewJSONLogger создаёт logger для stdout контейнера или системного процесса.
func NewJSONLogger(output io.Writer, level slog.Leveler) *slog.Logger {
	handler := slog.NewJSONHandler(output, &slog.HandlerOptions{Level: level})
	return slog.New(handler).With("service", "runsom")
}
