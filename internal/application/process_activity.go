package application

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

const PayoutAmountKopecks int64 = 150000

type ActivityProcessingResult struct {
	Status                      domain.ActivityStatus
	ServerActiveDurationSeconds int64
	Decision                    domain.ActivityDecision
	RewardAmountKopecks         *int64
}

type ActivityProcessingStore interface {
	ActivityReader
	SaveActivityResult(context.Context, uuid.UUID, ActivityProcessingResult) error
	AcceptActivityAndCreatePayout(context.Context, uuid.UUID, ActivityProcessingResult, domain.Payout) error
}

type ProcessActivity struct {
	activities ActivityProcessingStore
	logger     *slog.Logger
}

func NewProcessActivity(activities ActivityProcessingStore, logger *slog.Logger) ProcessActivity {
	return ProcessActivity{
		activities: activities,
		logger:     loggerOrDiscard(logger),
	}
}

func (uc ProcessActivity) Execute(ctx context.Context, activityID uuid.UUID) error {
	details, err := uc.activities.GetActivity(ctx, activityID)
	if err != nil {
		return err
	}

	decision := domain.EvaluateActivity(details.Activity)
	result := ActivityProcessingResult{
		ServerActiveDurationSeconds: int64(details.Activity.ActiveDuration() / time.Second),
		Decision:                    decision,
	}

	if decision == domain.ActivityAccepted {
		result.Status = domain.ActivityStatusAccepted

		payout := domain.Payout{
			ActivityID:    activityID,
			Status:        domain.PayoutStatusPending,
			AmountKopecks: PayoutAmountKopecks,
		}

		if err := uc.activities.AcceptActivityAndCreatePayout(ctx, activityID, result, payout); err != nil {
			return err
		}
		uc.logger.InfoContext(ctx, "activity accepted",
			"activity_id", activityID,
			"decision", decision,
			"active_duration_seconds", result.ServerActiveDurationSeconds,
			"payout_amount_kopecks", payout.AmountKopecks,
		)
		return nil
	}

	result.Status = domain.ActivityStatusRejected
	if err := uc.activities.SaveActivityResult(ctx, activityID, result); err != nil {
		return err
	}
	uc.logger.InfoContext(ctx, "activity rejected",
		"activity_id", activityID,
		"decision", decision,
		"active_duration_seconds", result.ServerActiveDurationSeconds,
	)
	return nil
}
