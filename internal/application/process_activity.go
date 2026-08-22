package application

import (
	"context"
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
}

func NewProcessActivity(activities ActivityProcessingStore) ProcessActivity {
	return ProcessActivity{
		activities: activities,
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

		return uc.activities.AcceptActivityAndCreatePayout(ctx, activityID, result, payout)
	}

	result.Status = domain.ActivityStatusRejected
	return uc.activities.SaveActivityResult(ctx, activityID, result)
}
