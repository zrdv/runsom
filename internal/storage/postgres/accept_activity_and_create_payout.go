package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

func (s *ActivityStore) AcceptActivityAndCreatePayout(ctx context.Context, activityID uuid.UUID, result application.ActivityProcessingResult, payout domain.Payout) error {
	if result.Status != domain.ActivityStatusAccepted {
		return fmt.Errorf("accept activity and create payout: unexpected activity status %q", result.Status)
	}

	if payout.Status != domain.PayoutStatusPending {
		return fmt.Errorf("accept activity and create payout: unexpected payout status %q", payout.Status)
	}

	if payout.ActivityID != activityID {
		return fmt.Errorf(
			"accept activity and create payout: activity IDs do not match: activity=%s payout=%s",
			activityID,
			payout.ActivityID,
		)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	defer tx.Rollback(ctx)

	const updateActivityQuery = `
		UPDATE activities
		SET
			status = $2,
			server_active_duration_seconds = $3,
			decision = $4,
			reward_amount_kopecks = NULL,
			updated_at = now()
		WHERE id = $1
			AND status = $5
	`

	commandTag, err := tx.Exec(
		ctx,
		updateActivityQuery,
		activityID,
		result.Status,
		result.ServerActiveDurationSeconds,
		result.Decision,
		domain.ActivityStatusProcessing,
	)
	if err != nil {
		return fmt.Errorf("accept activity: %w", err)
	}

	rowsAffected := commandTag.RowsAffected()

	if rowsAffected == 0 {
		return fmt.Errorf(
			"accept activity: activity %s is missing or not processing",
			activityID,
		)
	}

	if rowsAffected != 1 {
		return fmt.Errorf(
			"accept activity: updated %d rows, want 1",
			rowsAffected,
		)
	}

	const insertPayoutQuery = `
		INSERT INTO payouts (
			activity_id,
			status,
			amount_kopecks
		)
		VALUES ($1, $2, $3)
	`

	_, err = tx.Exec(
		ctx,
		insertPayoutQuery,
		activityID,
		payout.Status,
		payout.AmountKopecks,
	)
	if err != nil {
		return fmt.Errorf("insert payout: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}
