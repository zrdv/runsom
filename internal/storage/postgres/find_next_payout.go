package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

func (s *ActivityStore) FindNextProcessablePayout(ctx context.Context) (uuid.UUID, error) {
	const query = `
		SELECT activity_id 
		FROM payouts
		WHERE status IN ($1, $2, $3)
			AND next_attempt_at <= now()
		ORDER BY next_attempt_at, created_at, activity_id
		LIMIT 1
	`

	var activityID uuid.UUID
	err := s.pool.QueryRow(
		ctx,
		query,
		domain.PayoutStatusPending,
		domain.PayoutStatusPrepared,
		domain.PayoutStatusProcessing,
	).Scan(&activityID)

	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, application.ErrNoPayoutsToProcess
	}

	if err != nil {
		return uuid.Nil, fmt.Errorf("find next processable payout: %w", err)
	}

	return activityID, nil
}
