package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

type fakeActivityProcessingStore struct {
	details ActivityDetails
	getErr  error
	saveErr error
	payErr  error

	getID           uuid.UUID
	savedID         uuid.UUID
	savedResult     ActivityProcessingResult
	acceptedID      uuid.UUID
	acceptedResult  ActivityProcessingResult
	createdPayout   domain.Payout
	getCalled       bool
	saveCalled      bool
	acceptPayCalled bool
}

func (f *fakeActivityProcessingStore) GetActivity(_ context.Context, activityID uuid.UUID) (ActivityDetails, error) {
	f.getCalled = true
	f.getID = activityID
	return f.details, f.getErr
}

func (f *fakeActivityProcessingStore) SaveActivityResult(_ context.Context, activityID uuid.UUID, result ActivityProcessingResult) error {
	f.saveCalled = true
	f.savedID = activityID
	f.savedResult = result
	return f.saveErr
}

func (f *fakeActivityProcessingStore) AcceptActivityAndCreatePayout(_ context.Context, activityID uuid.UUID, result ActivityProcessingResult, payout domain.Payout) error {
	f.acceptPayCalled = true
	f.acceptedID = activityID
	f.acceptedResult = result
	f.createdPayout = payout
	return f.payErr
}

func TestProcessActivityExecuteAcceptedCreatesPayout(t *testing.T) {
	activityID := uuid.New()
	startedAt := time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC)
	store := &fakeActivityProcessingStore{
		details: ActivityDetails{
			Activity: domain.Activity{
				ID:         activityID,
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(100 * time.Minute),
				Steps:      8420,
			},
		},
	}

	err := NewProcessActivity(store, nil).Execute(context.Background(), activityID)

	if err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
	if !store.getCalled {
		t.Fatal("GetActivity() was not called")
	}
	if store.getID != activityID {
		t.Errorf("GetActivity() ID = %s, want %s", store.getID, activityID)
	}
	if !store.acceptPayCalled {
		t.Fatal("AcceptActivityAndCreatePayout() was not called")
	}
	if store.saveCalled {
		t.Error("SaveActivityResult() was called for an accepted activity")
	}
	if store.acceptedID != activityID {
		t.Errorf("AcceptActivityAndCreatePayout() ID = %s, want %s", store.acceptedID, activityID)
	}
	if store.acceptedResult.Status != domain.ActivityStatusAccepted {
		t.Errorf("activity status = %q, want %q", store.acceptedResult.Status, domain.ActivityStatusAccepted)
	}
	if store.acceptedResult.ServerActiveDurationSeconds != 6000 {
		t.Errorf("duration = %d, want 6000", store.acceptedResult.ServerActiveDurationSeconds)
	}
	if store.acceptedResult.Decision != domain.ActivityAccepted {
		t.Errorf("decision = %q, want %q", store.acceptedResult.Decision, domain.ActivityAccepted)
	}
	if store.acceptedResult.RewardAmountKopecks != nil {
		t.Errorf("reward = %d, want nil", *store.acceptedResult.RewardAmountKopecks)
	}
	if store.createdPayout.ActivityID != activityID {
		t.Errorf("payout activity ID = %s, want %s", store.createdPayout.ActivityID, activityID)
	}
	if store.createdPayout.Status != domain.PayoutStatusPending {
		t.Errorf("payout status = %q, want %q", store.createdPayout.Status, domain.PayoutStatusPending)
	}
	if store.createdPayout.AmountKopecks != 150000 {
		t.Errorf("payout amount = %d, want 150000", store.createdPayout.AmountKopecks)
	}
}

func TestProcessActivityExecuteRejectedSavesResultWithoutPayout(t *testing.T) {
	startedAt := time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		activity     domain.Activity
		wantDuration int64
		wantDecision domain.ActivityDecision
	}{
		{
			name: "short activity",
			activity: domain.Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(90*time.Minute - time.Second),
				Steps:      4000,
			},
			wantDuration: 5399,
			wantDecision: domain.ActivityRejectedShort,
		},
		{
			name: "activity without steps",
			activity: domain.Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(100 * time.Minute),
				Steps:      0,
			},
			wantDuration: 6000,
			wantDecision: domain.ActivityRejectedWithoutSteps,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			activityID := uuid.New()
			tt.activity.ID = activityID
			store := &fakeActivityProcessingStore{details: ActivityDetails{Activity: tt.activity}}

			err := NewProcessActivity(store, nil).Execute(context.Background(), activityID)

			if err != nil {
				t.Fatalf("Execute() error = %v, want nil", err)
			}
			if !store.saveCalled {
				t.Fatal("SaveActivityResult() was not called")
			}
			if store.acceptPayCalled {
				t.Error("AcceptActivityAndCreatePayout() was called for a rejected activity")
			}
			if store.savedID != activityID {
				t.Errorf("SaveActivityResult() ID = %s, want %s", store.savedID, activityID)
			}
			if store.savedResult.Status != domain.ActivityStatusRejected {
				t.Errorf("status = %q, want %q", store.savedResult.Status, domain.ActivityStatusRejected)
			}
			if store.savedResult.ServerActiveDurationSeconds != tt.wantDuration {
				t.Errorf("duration = %d, want %d", store.savedResult.ServerActiveDurationSeconds, tt.wantDuration)
			}
			if store.savedResult.Decision != tt.wantDecision {
				t.Errorf("decision = %q, want %q", store.savedResult.Decision, tt.wantDecision)
			}
			if store.savedResult.RewardAmountKopecks != nil {
				t.Errorf("reward = %d, want nil", *store.savedResult.RewardAmountKopecks)
			}
		})
	}
}

func TestProcessActivityExecuteGetError(t *testing.T) {
	wantErr := errors.New("get activity failed")
	store := &fakeActivityProcessingStore{getErr: wantErr}

	err := NewProcessActivity(store, nil).Execute(context.Background(), uuid.New())

	if !errors.Is(err, wantErr) {
		t.Errorf("Execute() error = %v, want %v", err, wantErr)
	}
	if !store.getCalled {
		t.Error("GetActivity() was not called")
	}
	if store.saveCalled {
		t.Error("SaveActivityResult() was called after get error")
	}
	if store.acceptPayCalled {
		t.Error("AcceptActivityAndCreatePayout() was called after get error")
	}
}

func TestProcessActivityExecuteSaveRejectedError(t *testing.T) {
	activityID := uuid.New()
	startedAt := time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC)
	wantErr := errors.New("save activity result failed")
	store := &fakeActivityProcessingStore{
		details: ActivityDetails{
			Activity: domain.Activity{
				ID:         activityID,
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(80 * time.Minute),
				Steps:      8420,
			},
		},
		saveErr: wantErr,
	}

	err := NewProcessActivity(store, nil).Execute(context.Background(), activityID)

	if !errors.Is(err, wantErr) {
		t.Errorf("Execute() error = %v, want %v", err, wantErr)
	}
	if !store.saveCalled {
		t.Error("SaveActivityResult() was not called")
	}
	if store.acceptPayCalled {
		t.Error("AcceptActivityAndCreatePayout() was called for a rejected activity")
	}
}

func TestProcessActivityExecuteCreatePayoutError(t *testing.T) {
	activityID := uuid.New()
	startedAt := time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC)
	wantErr := errors.New("create payout failed")
	store := &fakeActivityProcessingStore{
		details: ActivityDetails{
			Activity: domain.Activity{
				ID:         activityID,
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(100 * time.Minute),
				Steps:      8420,
			},
		},
		payErr: wantErr,
	}

	err := NewProcessActivity(store, nil).Execute(context.Background(), activityID)

	if !errors.Is(err, wantErr) {
		t.Errorf("Execute() error = %v, want %v", err, wantErr)
	}
	if !store.acceptPayCalled {
		t.Error("AcceptActivityAndCreatePayout() was not called")
	}
	if store.saveCalled {
		t.Error("SaveActivityResult() was called for an accepted activity")
	}
}
