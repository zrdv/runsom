package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

var _ application.ActivityHistoryStore = (*ActivityStore)(nil)

func (s *ActivityStore) ListActivities(ctx context.Context, limit int, offset int64) ([]application.ActivityHistoryRecord, error) {
	const query = `
		SELECT
			a.id,
			a.started_at,
			a.finished_at,
			a.pauses,
			a.status,
			a.server_active_duration_seconds,
			a.reward_amount_kopecks,
			p.status,
			p.amount_kopecks,
			p.credited_amount_kopecks,
			p.failure_reason
		FROM activities AS a
		LEFT JOIN payouts AS p ON p.activity_id = a.id
		ORDER BY a.started_at DESC, a.id DESC
		LIMIT $1
		OFFSET $2
	`

	rows, err := s.pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list activities: %w", err)
	}
	defer rows.Close()

	records := make([]application.ActivityHistoryRecord, 0, limit)
	for rows.Next() {
		var (
			record         application.ActivityHistoryRecord
			pausesJSON     []byte
			activityStatus string
			serverDuration pgtype.Int8
			rewardAmount   pgtype.Int8
			payoutStatus   pgtype.Text
			payoutAmount   pgtype.Int8
			creditedAmount pgtype.Int8
			failureReason  pgtype.Text
		)

		if err := rows.Scan(
			&record.Activity.ID,
			&record.Activity.StartedAt,
			&record.Activity.FinishedAt,
			&pausesJSON,
			&activityStatus,
			&serverDuration,
			&rewardAmount,
			&payoutStatus,
			&payoutAmount,
			&creditedAmount,
			&failureReason,
		); err != nil {
			return nil, fmt.Errorf("scan activity history row: %w", err)
		}

		if err := json.Unmarshal(pausesJSON, &record.Activity.Pauses); err != nil {
			return nil, fmt.Errorf("decode activity %s pauses: %w", record.Activity.ID, err)
		}

		record.Status = domain.ActivityStatus(activityStatus)
		if serverDuration.Valid {
			value := serverDuration.Int64
			record.ServerActiveDurationSeconds = &value
		}
		if rewardAmount.Valid {
			value := rewardAmount.Int64
			record.RewardAmountKopecks = &value
		}

		if payoutStatus.Valid {
			if !payoutAmount.Valid {
				return nil, fmt.Errorf("list activities: payout amount is missing for activity %s", record.Activity.ID)
			}

			record.Payout = &application.ActivityPayoutDetails{
				Status:        domain.PayoutStatus(payoutStatus.String),
				AmountKopecks: payoutAmount.Int64,
			}
			if creditedAmount.Valid {
				value := creditedAmount.Int64
				record.Payout.CreditedAmountKopecks = &value
			}
			if failureReason.Valid {
				value := domain.PayoutFailureReason(failureReason.String)
				record.Payout.FailureReason = &value
			}
		}

		records = append(records, record)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate activity history: %w", err)
	}

	return records, nil
}
