package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

type fakeActivityHistoryStore struct {
	records []ActivityHistoryRecord
	err     error
	limit   int
	offset  int64
	called  bool
}

func (f *fakeActivityHistoryStore) ListActivities(_ context.Context, limit int, offset int64) ([]ActivityHistoryRecord, error) {
	f.called = true
	f.limit = limit
	f.offset = offset
	return f.records, f.err
}

func TestListActivitiesBuildsPageAndDetectsNextPage(t *testing.T) {
	startedAt := time.Date(2026, time.August, 25, 8, 0, 0, 0, time.UTC)
	serverDuration := int64(5400)
	creditedAmount := int64(150000)
	store := &fakeActivityHistoryStore{
		records: []ActivityHistoryRecord{
			{
				Activity: domain.Activity{
					ID:         uuid.New(),
					StartedAt:  startedAt,
					FinishedAt: startedAt.Add(100 * time.Minute),
					Pauses: []domain.Pause{{
						StartedAt:  startedAt.Add(40 * time.Minute),
						FinishedAt: startedAt.Add(45 * time.Minute),
					}},
				},
				Status: domain.ActivityStatusProcessing,
			},
			{
				Activity:                    domain.Activity{ID: uuid.New(), FinishedAt: startedAt.Add(2 * time.Hour)},
				Status:                      domain.ActivityStatusAccepted,
				ServerActiveDurationSeconds: &serverDuration,
				Payout: &ActivityPayoutDetails{
					Status:                domain.PayoutStatusSucceeded,
					AmountKopecks:         150000,
					CreditedAmountKopecks: &creditedAmount,
				},
			},
			{
				Activity: domain.Activity{ID: uuid.New(), FinishedAt: startedAt.Add(3 * time.Hour)},
				Status:   domain.ActivityStatusRejected,
			},
		},
	}

	page, err := NewListActivities(store).Execute(context.Background(), 2, 2)
	if err != nil {
		t.Fatalf("list activities: %v", err)
	}
	if store.limit != 3 {
		t.Errorf("store limit = %d, want page size plus one = 3", store.limit)
	}
	if store.offset != 2 {
		t.Errorf("store offset = %d, want 2", store.offset)
	}
	if page.Page != 2 || page.PageSize != 2 || !page.HasNext {
		t.Errorf("page metadata = %+v, want page 2, size 2, has next", page)
	}
	if len(page.Activities) != 2 {
		t.Fatalf("activities count = %d, want 2", len(page.Activities))
	}

	processing := page.Activities[0]
	if processing.Outcome != ActivityOutcomeProcessing {
		t.Errorf("processing outcome = %q", processing.Outcome)
	}
	if processing.ActiveDurationSeconds != int64(95*time.Minute/time.Second) {
		t.Errorf("computed active duration = %d, want 5700", processing.ActiveDurationSeconds)
	}

	paid := page.Activities[1]
	if paid.Outcome != ActivityOutcomePaid {
		t.Errorf("paid outcome = %q", paid.Outcome)
	}
	if paid.ActiveDurationSeconds != serverDuration {
		t.Errorf("stored active duration = %d, want %d", paid.ActiveDurationSeconds, serverDuration)
	}
	if paid.PaidAmountKopecks == nil || *paid.PaidAmountKopecks != creditedAmount {
		t.Errorf("paid amount = %v, want %d", paid.PaidAmountKopecks, creditedAmount)
	}
}

func TestListActivitiesRejectsInvalidPagination(t *testing.T) {
	tests := []struct {
		page     int
		pageSize int
	}{
		{page: 0, pageSize: 20},
		{page: 1, pageSize: 0},
		{page: 1, pageSize: MaxActivityHistoryPageSize + 1},
	}

	for _, tt := range tests {
		store := &fakeActivityHistoryStore{}
		_, err := NewListActivities(store).Execute(context.Background(), tt.page, tt.pageSize)
		if !errors.Is(err, ErrInvalidPagination) {
			t.Errorf("Execute(%d, %d) error = %v, want ErrInvalidPagination", tt.page, tt.pageSize, err)
		}
		if store.called {
			t.Errorf("Execute(%d, %d) called store for invalid pagination", tt.page, tt.pageSize)
		}
	}
}

func TestResolveActivityOutcome(t *testing.T) {
	rewardAmount := int64(150000)
	creditedAmount := int64(150000)
	tests := []struct {
		name       string
		status     domain.ActivityStatus
		reward     *int64
		payout     *ActivityPayoutDetails
		want       ActivityOutcome
		simulated  bool
		wantAmount *int64
	}{
		{name: "activity processing", status: domain.ActivityStatusProcessing, want: ActivityOutcomeProcessing},
		{name: "activity rejected", status: domain.ActivityStatusRejected, want: ActivityOutcomeRejected},
		{name: "accepted without payout defensively processing", status: domain.ActivityStatusAccepted, want: ActivityOutcomeProcessing},
		{name: "payout pending", status: domain.ActivityStatusAccepted, payout: &ActivityPayoutDetails{Status: domain.PayoutStatusPending}, want: ActivityOutcomeProcessing},
		{name: "payout prepared", status: domain.ActivityStatusAccepted, payout: &ActivityPayoutDetails{Status: domain.PayoutStatusPrepared}, want: ActivityOutcomeProcessing},
		{name: "payout processing", status: domain.ActivityStatusAccepted, payout: &ActivityPayoutDetails{Status: domain.PayoutStatusProcessing}, want: ActivityOutcomeProcessing},
		{name: "payout succeeded", status: domain.ActivityStatusAccepted, payout: &ActivityPayoutDetails{Status: domain.PayoutStatusSucceeded, CreditedAmountKopecks: &creditedAmount}, want: ActivityOutcomePaid, wantAmount: &creditedAmount},
		{name: "payout not paid", status: domain.ActivityStatusAccepted, payout: &ActivityPayoutDetails{Status: domain.PayoutStatusNotPaid}, want: ActivityOutcomeNotPaid},
		{name: "legacy simulation", status: domain.ActivityStatusSimulated, reward: &rewardAmount, want: ActivityOutcomePaid, simulated: true, wantAmount: &rewardAmount},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, simulated, amount, err := resolveActivityOutcome(tt.status, tt.reward, tt.payout)
			if err != nil {
				t.Fatalf("resolve outcome: %v", err)
			}
			if got != tt.want || simulated != tt.simulated {
				t.Errorf("outcome = %q simulated=%t, want %q simulated=%t", got, simulated, tt.want, tt.simulated)
			}
			if !equalOptionalInt64(amount, tt.wantAmount) {
				t.Errorf("paid amount = %v, want %v", amount, tt.wantAmount)
			}
		})
	}
}

func TestResolveActivityOutcomeRejectsMalformedSuccess(t *testing.T) {
	_, _, _, err := resolveActivityOutcome(domain.ActivityStatusAccepted, nil, &ActivityPayoutDetails{Status: domain.PayoutStatusSucceeded})
	if err == nil {
		t.Fatal("malformed succeeded payout returned no error")
	}
}

func equalOptionalInt64(left *int64, right *int64) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}
