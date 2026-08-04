package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

type CreateActivityRequest struct {
	ID                    uuid.UUID      `json:"id"`
	StartedAt             time.Time      `json:"started_at"`
	FinishedAt            time.Time      `json:"finished_at"`
	ActiveDurationSeconds int64          `json:"active_duration_seconds"`
	TotalDurationSeconds  int64          `json:"total_duration_seconds"`
	Steps                 int64          `json:"steps"`
	Pauses                []PausesRequst `json:"pauses"`
	DeviceTimeZone        string         `json:"device_timezone"`
	SchemaVersion         int            `json:"schema_version"`
}

type PausesRequst struct {
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
}

func (r CreateActivityRequest) ToDomain() domain.Activity {
	pauses := make([]domain.Pause, 0, len(r.Pauses))
	for _, p := range r.Pauses {
		pauses = append(pauses, domain.Pause{
			StartedAt:  p.StartedAt,
			FinishedAt: p.FinishedAt,
		})
	}

	return domain.Activity{
		ID:             r.ID,
		StartedAt:      r.StartedAt,
		FinishedAt:     r.FinishedAt,
		Steps:          r.Steps,
		Pauses:         pauses,
		DeviceTimeZone: r.DeviceTimeZone,
		SchemaVersion:  r.SchemaVersion,
	}
}
