package observability

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestNewJSONLogger(t *testing.T) {
	var output bytes.Buffer
	logger := NewJSONLogger(&output, slog.LevelInfo)

	logger.Debug("hidden")
	logger.Info("started", "worker", "payout")

	var record map[string]any
	if err := json.Unmarshal(output.Bytes(), &record); err != nil {
		t.Fatalf("decode JSON log: %v; output = %q", err, output.String())
	}
	if record["level"] != "INFO" || record["msg"] != "started" {
		t.Errorf("record = %v, want INFO started", record)
	}
	if record["service"] != "runsom" || record["worker"] != "payout" {
		t.Errorf("attributes = %v, want service and worker", record)
	}
}
