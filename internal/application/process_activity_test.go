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
	details     ActivityDetails
	getErr      error
	saveErr     error
	getID       uuid.UUID
	savedID     uuid.UUID
	savedResult ActivityProcessingResult
	getCalled   bool
	saveCalled  bool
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

func TestProcessActivityExecute(t *testing.T) {
	startedAt := time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC)

	tests := []struct {
		name               string
		activity           domain.Activity
		wantStatus         domain.ActivityStatus
		wantDuration       int64
		wantDecision       domain.ActivityDecision
		wantReward         int64
		wantRewardAssigned bool
	}{
		{
			name: "accepted activity is simulated",
			activity: domain.Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(100 * time.Minute),
				Steps:      8420,
			},
			wantStatus:         domain.ActivityStatusSimulated,
			wantDuration:       6000,
			wantDecision:       domain.ActivityAccepted,
			wantReward:         SimulatedRewardAmountKopecks,
			wantRewardAssigned: true,
		},
		{
			name: "short activity is rejected",
			activity: domain.Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(90*time.Minute - time.Second),
				Steps:      4000,
			},
			wantStatus:   domain.ActivityStatusRejected,
			wantDuration: 5399,
			wantDecision: domain.ActivityRejectedShort,
		},
		{
			name: "activity without steps is rejected",
			activity: domain.Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(100 * time.Minute),
				Steps:      0,
			},
			wantStatus:   domain.ActivityStatusRejected,
			wantDuration: 6000,
			wantDecision: domain.ActivityRejectedWithoutSteps,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			activityID := uuid.New()
			tt.activity.ID = activityID
			store := &fakeActivityProcessingStore{details: ActivityDetails{Activity: tt.activity}}

			err := NewProcessActivity(store).Execute(context.Background(), activityID)
			if err != nil {
				t.Fatalf("Execute() error = %v, want nil", err)
			}
			if !store.getCalled {
				t.Fatal("GetActivity() was not called")
			}
			if !store.saveCalled {
				t.Fatal("SaveActivityResult() was not called")
			}
			if store.getID != activityID {
				t.Errorf("GetActivity() ID = %s, want %s", store.getID, activityID)
			}
			if store.savedID != activityID {
				t.Errorf("SaveActivityResult() ID = %s, want %s", store.savedID, activityID)
			}
			if store.savedResult.Status != tt.wantStatus {
				t.Errorf("status = %q, want %q", store.savedResult.Status, tt.wantStatus)
			}
			if store.savedResult.ServerActiveDurationSeconds != tt.wantDuration {
				t.Errorf("duration = %d, want %d", store.savedResult.ServerActiveDurationSeconds, tt.wantDuration)
			}
			if store.savedResult.Decision != tt.wantDecision {
				t.Errorf("decision = %q, want %q", store.savedResult.Decision, tt.wantDecision)
			}

			if tt.wantRewardAssigned {
				if store.savedResult.RewardAmountKopecks == nil {
					t.Fatal("reward is nil, want assigned reward")
				}
				if *store.savedResult.RewardAmountKopecks != tt.wantReward {
					t.Errorf("reward = %d, want %d", *store.savedResult.RewardAmountKopecks, tt.wantReward)
				}
			} else if store.savedResult.RewardAmountKopecks != nil {
				t.Errorf("reward = %d, want nil", *store.savedResult.RewardAmountKopecks)
			}
		})
	}
}

func TestProcessActivityExecuteGetError(t *testing.T) {
	wantErr := errors.New("get activity failed")
	store := &fakeActivityProcessingStore{getErr: wantErr}

	err := NewProcessActivity(store).Execute(context.Background(), uuid.New())

	if !errors.Is(err, wantErr) {
		t.Errorf("Execute() error = %v, want %v", err, wantErr)
	}
	if !store.getCalled {
		t.Error("GetActivity() was not called")
	}
	if store.saveCalled {
		t.Error("SaveActivityResult() was called after get error")
	}
}

func TestProcessActivityExecuteSaveError(t *testing.T) {
	activityID := uuid.New()
	startedAt := time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC)
	wantErr := errors.New("save activity result failed")
	store := &fakeActivityProcessingStore{
		details: ActivityDetails{
			Activity: domain.Activity{
				ID:         activityID,
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(100 * time.Minute),
				Steps:      8420,
			},
		},
		saveErr: wantErr,
	}

	err := NewProcessActivity(store).Execute(context.Background(), activityID)

	if !errors.Is(err, wantErr) {
		t.Errorf("Execute() error = %v, want %v", err, wantErr)
	}
	if !store.getCalled {
		t.Error("GetActivity() was not called")
	}
	if !store.saveCalled {
		t.Error("SaveActivityResult() was not called")
	}
}
