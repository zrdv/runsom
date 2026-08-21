package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

var _ application.ActivityProcessingStore = (*ActivityStore)(nil)

func (s *ActivityStore) SaveActivityResult(ctx context.Context, activityID uuid.UUID, result application.ActivityProcessingResult) error {
	const query = `
		UPDATE activities
		SET
			status = $2,
			server_active_duration_seconds = $3,
			decision = $4,
			reward_amount_kopecks = $5,
			updated_at = now()
		WHERE id = $1
			AND status = $6
	`

	commandTag, err := s.pool.Exec(ctx, query,
		activityID,
		result.Status,
		result.ServerActiveDurationSeconds,
		result.Decision,
		result.RewardAmountKopecks,
		domain.ActivityStatusProcessing,
	)
	if err != nil {
		return fmt.Errorf("save activity result: %w", err)
	}

	if commandTag.RowsAffected() == 0 {
		return fmt.Errorf("save activity result: activity %s is missing or not processing", activityID)
	}

	if commandTag.RowsAffected() != 1 {
		return fmt.Errorf("save activity result: updated %d rows, want 1", commandTag.RowsAffected())
	}

	return nil
}
