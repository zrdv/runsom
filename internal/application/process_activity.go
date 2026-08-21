package application

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

const SimulatedRewardAmountKopecks int64 = 150000

type ActivityProcessingResult struct {
	Status                      domain.ActivityStatus
	ServerActiveDurationSeconds int64
	Decision                    domain.ActivityDecision
	RewardAmountKopecks         *int64
}

type ActivityProcessingStore interface {
	ActivityReader
	SaveActivityResult(context.Context, uuid.UUID, ActivityProcessingResult) error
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
		reward := SimulatedRewardAmountKopecks
		result.Status = domain.ActivityStatusSimulated
		result.RewardAmountKopecks = &reward
	} else {
		result.Status = domain.ActivityStatusRejected
	}

	return uc.activities.SaveActivityResult(ctx, activityID, result)
}
