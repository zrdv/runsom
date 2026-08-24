package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

var _ application.PayoutReader = (*ActivityStore)(nil)

func (s *ActivityStore) GetPayout(ctx context.Context, activityID uuid.UUID) (application.PayoutDetails, error) {
	const query = `
		SELECT
			activity_id,
			status,
			amount_kopecks,
			contract_amount_kopecks,
			credited_amount_kopecks,
			request_id,
			payment_id,
			failure_reason,
			provider_error_code,
			process_attempts,
			next_attempt_at,
			created_at,
			updated_at
		FROM payouts
		WHERE activity_id = $1
	`

	var (
		details               application.PayoutDetails
		status                string
		contractAmountKopecks pgtype.Int8
		creditedAmountKopecks pgtype.Int8
		failureReason         pgtype.Text
	)

	err := s.pool.QueryRow(ctx, query, activityID).Scan(
		&details.Payout.ActivityID,
		&status,
		&details.Payout.AmountKopecks,
		&contractAmountKopecks,
		&creditedAmountKopecks,
		&details.RequestID,
		&details.PaymentID,
		&failureReason,
		&details.ProviderErrorCode,
		&details.ProcessAttempts,
		&details.NextAttemptAt,
		&details.CreatedAt,
		&details.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return application.PayoutDetails{}, fmt.Errorf("%w for activity ID: %s", application.ErrPayoutNotFound, activityID)
	}

	if err != nil {
		return application.PayoutDetails{}, fmt.Errorf("get payout: %w", err)
	}

	details.Payout.Status = domain.PayoutStatus(status)

	if contractAmountKopecks.Valid {
		value := contractAmountKopecks.Int64
		details.ContractAmountKopecks = &value
	}

	if creditedAmountKopecks.Valid {
		value := creditedAmountKopecks.Int64
		details.CreditedAmountKopecks = &value
	}

	if failureReason.Valid {
		value := domain.PayoutFailureReason(failureReason.String)
		details.FailureReason = &value
	}

	return details, nil
}
