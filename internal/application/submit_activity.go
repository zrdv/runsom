package application

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

// ActivitySubmissionStore интерфейс к базе данных с activities и очередью задач
type ActivitySubmissionStore interface {
	CreateProcessingActivity(context.Context, domain.Activity) (time.Time, error)
}

type ActivityReceipt struct {
	ID         uuid.UUID
	Status     domain.ActivityStatus
	ReceivedAt time.Time
}

// SubmitActivity принимает активность, чтобы сохранить её в базе данных для последующей обработки
type SubmitActivity struct {
	activities ActivitySubmissionStore
}

func NewSubmitActivity(store ActivitySubmissionStore) SubmitActivity {
	return SubmitActivity{
		activities: store,
	}
}

func (uc SubmitActivity) Execute(ctx context.Context, activity domain.Activity) (ActivityReceipt, error) {
	receivedAt, err := uc.activities.CreateProcessingActivity(ctx, activity)
	if err != nil {
		return ActivityReceipt{}, err
	}

	return ActivityReceipt{
		ID:         activity.ID,
		Status:     domain.ActivityStatusProcessing,
		ReceivedAt: receivedAt,
	}, nil
}
