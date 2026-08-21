package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

var _ application.ActivityReader = (*ActivityStore)(nil)

func (s *ActivityStore) GetActivity(ctx context.Context, activityID uuid.UUID) (application.ActivityDetails, error) {
	const query = `
		SELECT
			id,
			started_at,
			finished_at,
			steps,
			pauses,
			device_time_zone,
			schema_version,
			status,
			server_active_duration_seconds,
			decision,
			reward_amount_kopecks,
			received_at
		FROM activities
		WHERE id = $1
	`

	var (
		details        application.ActivityDetails
		pausesJSON     []byte
		status         string
		serverDuration pgtype.Int8
		decision       pgtype.Text
		rewardAmount   pgtype.Int8
	)

	err := s.pool.QueryRow(ctx, query, activityID).Scan(
		&details.Activity.ID,
		&details.Activity.StartedAt,
		&details.Activity.FinishedAt,
		&details.Activity.Steps,
		&pausesJSON,
		&details.Activity.DeviceTimeZone,
		&details.Activity.SchemaVersion,
		&status,
		&serverDuration,
		&decision,
		&rewardAmount,
		&details.ReceivedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.ActivityDetails{}, fmt.Errorf("%w: %s", application.ErrActivityNotFound, activityID)
	}

	if err != nil {
		return application.ActivityDetails{}, fmt.Errorf("get activity: %w", err)
	}

	if err := json.Unmarshal(pausesJSON, &details.Activity.Pauses); err != nil {
		return application.ActivityDetails{}, fmt.Errorf("unmarshal activity pauses: %w", err)
	}

	details.Status = domain.ActivityStatus(status)

	if serverDuration.Valid {
		value := serverDuration.Int64
		details.ServerActiveDurationSeconds = &value
	}

	if decision.Valid {
		value := domain.ActivityDecision(decision.String)
		details.Decision = &value
	}

	if rewardAmount.Valid {
		value := rewardAmount.Int64
		details.RewardAmountKopecks = &value
	}

	return details, nil
}
