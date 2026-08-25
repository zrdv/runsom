package application

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

type ActivityDetails struct {
	Activity                    domain.Activity
	Status                      domain.ActivityStatus
	Outcome                     ActivityOutcome
	Simulated                   bool
	ServerActiveDurationSeconds *int64
	Decision                    *domain.ActivityDecision
	RewardAmountKopecks         *int64
	Payout                      *ActivityPayoutDetails
	ReceivedAt                  time.Time
}

// ActivityPayoutDetails содержит публичное состояние выплаты, связанной с
// принятой активностью. Технические идентификаторы провайдера здесь намеренно
// не раскрываются.
type ActivityPayoutDetails struct {
	Status                domain.PayoutStatus
	AmountKopecks         int64
	CreditedAmountKopecks *int64
	FailureReason         *domain.PayoutFailureReason
}

type ActivityReader interface {
	GetActivity(context.Context, uuid.UUID) (ActivityDetails, error)
}

type GetActivity struct {
	activities ActivityReader
}

func NewGetActivity(activities ActivityReader) GetActivity {
	return GetActivity{
		activities: activities,
	}
}

func (uc GetActivity) Execute(ctx context.Context, activityID uuid.UUID) (ActivityDetails, error) {
	details, err := uc.activities.GetActivity(ctx, activityID)
	if err != nil {
		return ActivityDetails{}, err
	}

	outcome, simulated, _, err := resolveActivityOutcome(details.Status, details.RewardAmountKopecks, details.Payout)
	if err != nil {
		return ActivityDetails{}, fmt.Errorf("get activity %s outcome: %w", activityID, err)
	}
	details.Outcome = outcome
	details.Simulated = simulated

	return details, nil
}
