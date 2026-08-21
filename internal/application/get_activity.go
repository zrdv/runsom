package application

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

type ActivityDetails struct {
	Activity                    domain.Activity
	Status                      domain.ActivityStatus
	ServerActiveDurationSeconds *int64
	Decision                    *domain.ActivityDecision
	RewardAmountKopecks         *int64
	ReceivedAt                  time.Time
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
	return uc.activities.GetActivity(ctx, activityID)
}
