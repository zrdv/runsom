package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

const logLevelEnvironment = "LOG_LEVEL"

// LoadLogLevel загружает минимальный уровень логирования из LOG_LEVEL.
// Поддерживаются стандартные значения debug, info, warn и error.
func LoadLogLevel() (slog.Level, error) {
	value := strings.TrimSpace(os.Getenv(logLevelEnvironment))
	if value == "" {
		return slog.LevelInfo, nil
	}

	var level slog.Level
	if err := level.UnmarshalText([]byte(value)); err != nil {
		return 0, fmt.Errorf("parse %s: %w", logLevelEnvironment, err)
	}
	return level, nil
}
