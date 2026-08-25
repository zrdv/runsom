package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

func (s *ActivityStore) FindNextPageActivities(ctx context.Context, limit, offset int) ([]application.ActivityWithPayout, error) {
	const query = `
		SELECT
			a.id,
			a.started_at,
			a.finished_at,
			a.steps,
			a.pauses,
			a.decision,
			p.credited_amount_kopecks,
			p.status,
			p.failure_reason
		FROM activities a
		LEFT JOIN payouts p
			ON p.activity_id = a.id
		WHERE a.status <> 'processing'
		ORDER BY a.started_at DESC, a.id DESC
		LIMIT $1
		OFFSET $2;
	`

	rows, err := s.pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("query activities: %w", err)
	}
	defer rows.Close()

	result := make([]application.ActivityWithPayout, 0, limit)

	for rows.Next() {
		var (
			a                   application.ActivityWithPayout
			pausesJSON          []byte
			decision            pgtype.Text
			amountKopecks       pgtype.Int8
			payoutStatus        pgtype.Text
			payoutFailureReason pgtype.Text
		)

		if err := rows.Scan(
			&a.Activity.ID,
			&a.Activity.StartedAt,
			&a.Activity.FinishedAt,
			&a.Activity.Steps,
			&pausesJSON,
			&decision,
			&amountKopecks,
			&payoutStatus,
			&payoutFailureReason,
		); err != nil {
			return nil, fmt.Errorf("scan activity: %w", err)
		}

		if err := json.Unmarshal(pausesJSON, &a.Activity.Pauses); err != nil {
			return nil, fmt.Errorf("unmarshal activity pauses: %w", err)
		}

		if decision.Valid {
			val := domain.ActivityDecision(decision.String)
			a.Decision = &val
		}

		if amountKopecks.Valid {
			val := amountKopecks.Int64
			a.CreditedAmountKopecks = &val
		}

		if payoutStatus.Valid {
			val := domain.PayoutStatus(payoutStatus.String)
			a.PayoutStatus = &val
		}

		if payoutFailureReason.Valid {
			val := domain.PayoutFailureReason(payoutFailureReason.String)
			a.PayoutFailureReason = &val
		}

		result = append(result, a)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate activities: %w", err)
	}

	return result, nil
}
