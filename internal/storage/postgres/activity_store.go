package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

var _ application.ActivitySubmissionStore = (*ActivityStore)(nil)

type ActivityStore struct {
	pool *pgxpool.Pool
}

func NewActivityStore(pool *pgxpool.Pool) *ActivityStore {
	return &ActivityStore{
		pool: pool,
	}
}

func (s *ActivityStore) CreateProcessingActivity(ctx context.Context, activity domain.Activity) (time.Time, error) {
	pausesJSON, err := json.Marshal(activity.Pauses)
	if err != nil {
		return time.Time{}, fmt.Errorf("marshal activity pauses: %w", err)
	}

	const query = `
		INSERT INTO activities (
			id,
			started_at,
			finished_at,
			steps,
			pauses,
			device_time_zone,
			schema_version,
			status
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING received_at
	`

	var receivedAt time.Time
	err = s.pool.QueryRow(
		ctx,
		query,
		activity.ID,
		activity.StartedAt,
		activity.FinishedAt,
		activity.Steps,
		pausesJSON,
		activity.DeviceTimeZone,
		activity.SchemaVersion,
		domain.ActivityStatusProcessing,
	).Scan(&receivedAt)
	if err != nil {
		var pgError *pgconn.PgError

		if errors.As(err, &pgError) && pgError.Code == "23505" && pgError.ConstraintName == "activities_pkey" {
			return time.Time{}, fmt.Errorf("%w: %s", application.ErrActivityAlreadyExists, activity.ID)
		}

		return time.Time{}, fmt.Errorf("insert processing activity: %w", err)
	}

	return receivedAt, nil
}
