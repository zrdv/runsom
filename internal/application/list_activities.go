package application

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

const MaxActivityHistoryPageSize = 100

// ActivityOutcome объединяет состояние activity и связанного payout в один
// понятный клиенту результат. Русское отображение значения выбирает Tracker.
type ActivityOutcome string

const (
	ActivityOutcomeProcessing ActivityOutcome = "processing"
	ActivityOutcomePaid       ActivityOutcome = "paid"
	ActivityOutcomeNotPaid    ActivityOutcome = "not_paid"
	ActivityOutcomeRejected   ActivityOutcome = "rejected"
)

// ActivityHistoryRecord содержит сохранённые данные, необходимые application-
// сценарию для построения одной карточки истории.
type ActivityHistoryRecord struct {
	Activity                    domain.Activity
	Status                      domain.ActivityStatus
	ServerActiveDurationSeconds *int64
	RewardAmountKopecks         *int64
	Payout                      *ActivityPayoutDetails
}

// ActivityHistoryItem является готовой проекцией карточки для Tracker.
type ActivityHistoryItem struct {
	ID                    uuid.UUID
	Outcome               ActivityOutcome
	Simulated             bool
	FinishedAt            time.Time
	ActiveDurationSeconds int64
	PaidAmountKopecks     *int64
}

type ActivityHistoryPage struct {
	Activities []ActivityHistoryItem
	Page       int
	PageSize   int
	HasNext    bool
}

type ActivityHistoryStore interface {
	ListActivities(context.Context, int, int64) ([]ActivityHistoryRecord, error)
}

type ListActivities struct {
	activities ActivityHistoryStore
}

func NewListActivities(activities ActivityHistoryStore) ListActivities {
	return ListActivities{activities: activities}
}

func (uc ListActivities) Execute(ctx context.Context, page int, pageSize int) (ActivityHistoryPage, error) {
	if page < 1 || pageSize < 1 || pageSize > MaxActivityHistoryPageSize {
		return ActivityHistoryPage{}, ErrInvalidPagination
	}
	if int64(page-1) > math.MaxInt64/int64(pageSize) {
		return ActivityHistoryPage{}, ErrInvalidPagination
	}

	offset := int64(page-1) * int64(pageSize)
	records, err := uc.activities.ListActivities(ctx, pageSize+1, offset)
	if err != nil {
		return ActivityHistoryPage{}, err
	}

	hasNext := len(records) > pageSize
	if hasNext {
		records = records[:pageSize]
	}

	items := make([]ActivityHistoryItem, 0, len(records))
	for _, record := range records {
		outcome, simulated, paidAmount, err := resolveActivityOutcome(record.Status, record.RewardAmountKopecks, record.Payout)
		if err != nil {
			return ActivityHistoryPage{}, fmt.Errorf("build activity history item %s: %w", record.Activity.ID, err)
		}

		activeDurationSeconds := int64(record.Activity.ActiveDuration() / time.Second)
		if record.ServerActiveDurationSeconds != nil {
			activeDurationSeconds = *record.ServerActiveDurationSeconds
		}

		items = append(items, ActivityHistoryItem{
			ID:                    record.Activity.ID,
			Outcome:               outcome,
			Simulated:             simulated,
			FinishedAt:            record.Activity.FinishedAt,
			ActiveDurationSeconds: activeDurationSeconds,
			PaidAmountKopecks:     paidAmount,
		})
	}

	return ActivityHistoryPage{
		Activities: items,
		Page:       page,
		PageSize:   pageSize,
		HasNext:    hasNext,
	}, nil
}

func resolveActivityOutcome(status domain.ActivityStatus, rewardAmountKopecks *int64, payout *ActivityPayoutDetails) (ActivityOutcome, bool, *int64, error) {
	switch status {
	case domain.ActivityStatusProcessing:
		return ActivityOutcomeProcessing, false, nil, nil
	case domain.ActivityStatusRejected:
		return ActivityOutcomeRejected, false, nil, nil
	case domain.ActivityStatusSimulated:
		if payout != nil && payout.Status == domain.PayoutStatusSucceeded {
			return ActivityOutcomePaid, true, payout.CreditedAmountKopecks, nil
		}
		return ActivityOutcomePaid, true, rewardAmountKopecks, nil
	case domain.ActivityStatusAccepted:
		if payout == nil {
			return ActivityOutcomeProcessing, false, nil, nil
		}

		switch payout.Status {
		case domain.PayoutStatusPending, domain.PayoutStatusPrepared, domain.PayoutStatusProcessing:
			return ActivityOutcomeProcessing, false, nil, nil
		case domain.PayoutStatusSucceeded:
			if payout.CreditedAmountKopecks == nil {
				return "", false, nil, fmt.Errorf("succeeded payout has no credited amount")
			}
			return ActivityOutcomePaid, false, payout.CreditedAmountKopecks, nil
		case domain.PayoutStatusNotPaid:
			return ActivityOutcomeNotPaid, false, nil, nil
		default:
			return "", false, nil, fmt.Errorf("unsupported payout status %q", payout.Status)
		}
	default:
		return "", false, nil, fmt.Errorf("unsupported activity status %q", status)
	}
}
