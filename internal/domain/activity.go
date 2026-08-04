package domain

import (
	"time"

	"github.com/google/uuid"
)

type Activity struct {
	ID             uuid.UUID
	StartedAt      time.Time
	FinishedAt     time.Time
	Steps          int64
	Pauses         []Pause
	DeviceTimeZone string
	SchemaVersion  int
}

type Pause struct {
	StartedAt  time.Time
	FinishedAt time.Time
}

func (a Activity) TotalDuration() time.Duration {
	return a.FinishedAt.Sub(a.StartedAt)
}

func (a Activity) PausedDuration() time.Duration {
	var pauses time.Duration
	for _, p := range a.Pauses {
		pauses += p.FinishedAt.Sub(p.StartedAt)
	}
	return pauses
}

func (a Activity) ActiveDuration() time.Duration {
	return a.TotalDuration() - a.PausedDuration()
}
