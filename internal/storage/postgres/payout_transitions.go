package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

var _ application.ProcessPayoutStore = (*ActivityStore)(nil)

// MarkPayoutPrepared атомарно переводит pending-выплату в prepared.
func (s *ActivityStore) MarkPayoutPrepared(ctx context.Context, activityID uuid.UUID, requestID string, contractAmountKopecks int64) error {
	if requestID == "" {
		return fmt.Errorf("mark payout prepared: request ID is empty")
	}
	if contractAmountKopecks <= 0 {
		return fmt.Errorf("mark payout prepared: contract amount must be positive")
	}

	const query = `
		UPDATE payouts
		SET
			status = $2,
			request_id = $3,
			contract_amount_kopecks = $4,
			failure_reason = NULL,
			provider_error_code = NULL,
			process_attempts = process_attempts + 1,
			next_attempt_at = now(),
			updated_at = now()
		WHERE activity_id = $1
			AND status = $5
			AND request_id IS NULL
			AND $4 >= amount_kopecks
	`

	commandTag, err := s.pool.Exec(ctx, query, activityID, domain.PayoutStatusPrepared, requestID, contractAmountKopecks, domain.PayoutStatusPending)
	if err != nil {
		return fmt.Errorf("mark payout prepared: %w", err)
	}

	return requireSinglePayoutTransition(commandTag, activityID, "mark prepared")
}

// MarkPayoutNotPaid окончательно завершает незавершённую выплату без перечисления денег.
func (s *ActivityStore) MarkPayoutNotPaid(ctx context.Context, activityID uuid.UUID, failureReason domain.PayoutFailureReason, providerErrorCode string) error {
	if failureReason == "" {
		return fmt.Errorf("mark payout not paid: failure reason is empty")
	}
	if providerErrorCode == "" {
		return fmt.Errorf("mark payout not paid: provider error code is empty")
	}

	const query = `
		UPDATE payouts
		SET
			status = $2,
			failure_reason = $3,
			provider_error_code = $4,
			payment_id = NULL,
			credited_amount_kopecks = NULL,
			process_attempts = process_attempts + 1,
			updated_at = now()
		WHERE activity_id = $1
			AND status IN ($5, $6, $7)
			AND payment_id IS NULL
	`

	commandTag, err := s.pool.Exec(
		ctx,
		query,
		activityID,
		domain.PayoutStatusNotPaid,
		failureReason,
		providerErrorCode,
		domain.PayoutStatusPending,
		domain.PayoutStatusPrepared,
		domain.PayoutStatusProcessing,
	)
	if err != nil {
		return fmt.Errorf("mark payout not paid: %w", err)
	}

	return requireSinglePayoutTransition(commandTag, activityID, "mark not paid")
}

// MarkPayoutSucceeded атомарно сохраняет подтверждённый перевод и фактически зачисленную сумму.
func (s *ActivityStore) MarkPayoutSucceeded(ctx context.Context, activityID uuid.UUID, paymentID string, creditedAmountKopecks int64) error {
	if paymentID == "" {
		return fmt.Errorf("mark payout succeeded: payment ID is empty")
	}
	if creditedAmountKopecks <= 0 {
		return fmt.Errorf("mark payout succeeded: credited amount must be positive")
	}

	const query = `
		UPDATE payouts
		SET
			status = $2,
			payment_id = $3,
			credited_amount_kopecks = $4,
			failure_reason = NULL,
			provider_error_code = NULL,
			process_attempts = process_attempts + 1,
			updated_at = now()
		WHERE activity_id = $1
			AND status IN ($5, $6)
			AND request_id IS NOT NULL
			AND $4 = amount_kopecks
	`

	commandTag, err := s.pool.Exec(
		ctx,
		query,
		activityID,
		domain.PayoutStatusSucceeded,
		paymentID,
		creditedAmountKopecks,
		domain.PayoutStatusPrepared,
		domain.PayoutStatusProcessing,
	)
	if err != nil {
		return fmt.Errorf("mark payout succeeded: %w", err)
	}

	return requireSinglePayoutTransition(commandTag, activityID, "mark succeeded")
}

// SchedulePayoutPreparationRetry оставляет выплату pending и откладывает новую подготовку.
func (s *ActivityStore) SchedulePayoutPreparationRetry(ctx context.Context, activityID uuid.UUID, retryAfter time.Duration) error {
	retryMilliseconds, err := payoutRetryMilliseconds(retryAfter)
	if err != nil {
		return fmt.Errorf("schedule payout preparation retry: %w", err)
	}

	const query = `
		UPDATE payouts
		SET
			process_attempts = process_attempts + 1,
			next_attempt_at = now() + ($2 * interval '1 millisecond'),
			updated_at = now()
		WHERE activity_id = $1
			AND status = $3
			AND request_id IS NULL
	`

	commandTag, err := s.pool.Exec(ctx, query, activityID, retryMilliseconds, domain.PayoutStatusPending)
	if err != nil {
		return fmt.Errorf("schedule payout preparation retry: %w", err)
	}

	return requireSinglePayoutTransition(commandTag, activityID, "schedule preparation retry")
}

// SchedulePayoutPaymentRetry переводит выплату в processing и откладывает проверку того же request_id.
func (s *ActivityStore) SchedulePayoutPaymentRetry(ctx context.Context, activityID uuid.UUID, retryAfter time.Duration) error {
	retryMilliseconds, err := payoutRetryMilliseconds(retryAfter)
	if err != nil {
		return fmt.Errorf("schedule payout payment retry: %w", err)
	}

	const query = `
		UPDATE payouts
		SET
			status = $2,
			process_attempts = process_attempts + 1,
			next_attempt_at = now() + ($3 * interval '1 millisecond'),
			updated_at = now()
		WHERE activity_id = $1
			AND status IN ($4, $5)
			AND request_id IS NOT NULL
	`

	commandTag, err := s.pool.Exec(
		ctx,
		query,
		activityID,
		domain.PayoutStatusProcessing,
		retryMilliseconds,
		domain.PayoutStatusPrepared,
		domain.PayoutStatusProcessing,
	)
	if err != nil {
		return fmt.Errorf("schedule payout payment retry: %w", err)
	}

	return requireSinglePayoutTransition(commandTag, activityID, "schedule payment retry")
}

func payoutRetryMilliseconds(retryAfter time.Duration) (int64, error) {
	if retryAfter < time.Millisecond {
		return 0, fmt.Errorf("retry delay must be at least one millisecond")
	}
	return retryAfter.Milliseconds(), nil
}

func requireSinglePayoutTransition(commandTag pgconn.CommandTag, activityID uuid.UUID, transition string) error {
	if commandTag.RowsAffected() != 1 {
		return fmt.Errorf("%w: cannot %s payout for activity %s", application.ErrPayoutStateConflict, transition, activityID)
	}
	return nil
}
