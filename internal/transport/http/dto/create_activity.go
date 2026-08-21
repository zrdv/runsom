package dto

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

const SupportedSchemaVersion = 1

type CreateActivityRequest struct {
	ID                    uuid.UUID      `json:"id"`
	StartedAt             time.Time      `json:"started_at"`
	FinishedAt            time.Time      `json:"finished_at"`
	ActiveDurationSeconds int64          `json:"active_duration_seconds"`
	TotalDurationSeconds  int64          `json:"total_duration_seconds"`
	Steps                 *int64         `json:"steps"`
	Pauses                []PauseRequest `json:"pauses"`
	DeviceTimeZone        string         `json:"device_timezone"`
	SchemaVersion         *int           `json:"schema_version"`
}

type PauseRequest struct {
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
}

func (r CreateActivityRequest) ToDomain() domain.Activity {
	pauses := make([]domain.Pause, 0, len(r.Pauses))

	for _, pause := range r.Pauses {
		pauses = append(pauses, domain.Pause{
			StartedAt:  pause.StartedAt,
			FinishedAt: pause.FinishedAt,
		})
	}

	return domain.Activity{
		ID:             r.ID,
		StartedAt:      r.StartedAt,
		FinishedAt:     r.FinishedAt,
		Steps:          *r.Steps,
		Pauses:         pauses,
		DeviceTimeZone: r.DeviceTimeZone,
		SchemaVersion:  *r.SchemaVersion,
	}
}

func (r CreateActivityRequest) Validate() error {
	if r.ID == uuid.Nil {
		return errors.New("id is required")
	}

	if r.StartedAt.IsZero() {
		return errors.New("started_at is required")
	}

	if r.FinishedAt.IsZero() {
		return errors.New("finished_at is required")
	}

	if r.Steps == nil {
		return errors.New("steps is required")
	}

	if r.Pauses == nil {
		return errors.New("pauses is required")
	}

	if r.DeviceTimeZone == "" {
		return errors.New("device_timezone is required")
	}

	if r.SchemaVersion == nil {
		return errors.New("schema_version is required")
	}

	for i, pause := range r.Pauses {
		if pause.StartedAt.IsZero() {
			return fmt.Errorf("pauses[%d].started_at is required", i)
		}

		if pause.FinishedAt.IsZero() {
			return fmt.Errorf("pauses[%d].finished_at is required", i)
		}
	}

	return nil
}

func (r CreateActivityRequest) HasSupportedSchemaVersion() bool {
	return r.SchemaVersion != nil &&
		*r.SchemaVersion == SupportedSchemaVersion
}
