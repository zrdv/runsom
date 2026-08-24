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
			a.id,
			a.started_at,
			a.finished_at,
			a.steps,
			a.pauses,
			a.device_time_zone,
			a.schema_version,
			a.status,
			a.server_active_duration_seconds,
			a.decision,
			a.reward_amount_kopecks,
			a.received_at,
			p.status,
			p.amount_kopecks,
			p.credited_amount_kopecks,
			p.failure_reason
		FROM activities AS a
		LEFT JOIN payouts AS p ON p.activity_id = a.id
		WHERE a.id = $1
	`

	var (
		details        application.ActivityDetails
		pausesJSON     []byte
		status         string
		serverDuration pgtype.Int8
		decision       pgtype.Text
		rewardAmount   pgtype.Int8
		payoutStatus   pgtype.Text
		payoutAmount   pgtype.Int8
		creditedAmount pgtype.Int8
		failureReason  pgtype.Text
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
		&payoutStatus,
		&payoutAmount,
		&creditedAmount,
		&failureReason,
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

	if payoutStatus.Valid {
		if !payoutAmount.Valid {
			return application.ActivityDetails{}, fmt.Errorf("get activity: payout amount is missing")
		}

		payout := application.ActivityPayoutDetails{
			Status:        domain.PayoutStatus(payoutStatus.String),
			AmountKopecks: payoutAmount.Int64,
		}
		if creditedAmount.Valid {
			value := creditedAmount.Int64
			payout.CreditedAmountKopecks = &value
		}
		if failureReason.Valid {
			value := domain.PayoutFailureReason(failureReason.String)
			payout.FailureReason = &value
		}
		details.Payout = &payout
	}

	return details, nil
}
