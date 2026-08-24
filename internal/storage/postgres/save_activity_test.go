package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

func TestProcessActivityWithPostgres(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(pool.Close)

	store := NewActivityStore(pool)
	processor := application.NewProcessActivity(store, nil)
	startedAt := time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC)

	tests := []struct {
		name             string
		activity         domain.Activity
		wantStatus       domain.ActivityStatus
		wantDuration     int64
		wantDecision     domain.ActivityDecision
		wantPayout       bool
		wantPayoutAmount int64
	}{
		{
			name: "accepted activity creates pending payout",
			activity: domain.Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(100 * time.Minute),
				Steps:      8420,
				Pauses: []domain.Pause{
					{
						StartedAt:  startedAt.Add(40 * time.Minute),
						FinishedAt: startedAt.Add(45 * time.Minute),
					},
				},
				DeviceTimeZone: "Europe/Moscow",
				SchemaVersion:  1,
			},
			wantStatus:       domain.ActivityStatusAccepted,
			wantDuration:     5700,
			wantDecision:     domain.ActivityAccepted,
			wantPayout:       true,
			wantPayoutAmount: application.PayoutAmountKopecks,
		},
		{
			name: "short activity is rejected",
			activity: domain.Activity{
				StartedAt:      startedAt,
				FinishedAt:     startedAt.Add(80 * time.Minute),
				Steps:          5000,
				Pauses:         []domain.Pause{},
				DeviceTimeZone: "Europe/Moscow",
				SchemaVersion:  1,
			},
			wantStatus:   domain.ActivityStatusRejected,
			wantDuration: 4800,
			wantDecision: domain.ActivityRejectedShort,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.activity.ID = uuid.New()
			activityID := tt.activity.ID

			t.Cleanup(func() {
				cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cleanupCancel()

				if _, err := pool.Exec(cleanupCtx, "DELETE FROM payouts WHERE activity_id = $1", activityID); err != nil {
					t.Errorf("delete test payout: %v", err)
				}
				if _, err := pool.Exec(cleanupCtx, "DELETE FROM activities WHERE id = $1", activityID); err != nil {
					t.Errorf("delete test activity: %v", err)
				}
			})

			if _, err := store.CreateProcessingActivity(ctx, tt.activity); err != nil {
				t.Fatalf("create processing activity: %v", err)
			}

			if err := processor.Execute(ctx, activityID); err != nil {
				t.Fatalf("process activity: %v", err)
			}

			details, err := store.GetActivity(ctx, activityID)
			if err != nil {
				t.Fatalf("get processed activity: %v", err)
			}

			if details.Status != tt.wantStatus {
				t.Errorf("status = %q, want %q", details.Status, tt.wantStatus)
			}
			if details.ServerActiveDurationSeconds == nil {
				t.Fatal("server active duration is nil")
			}
			if *details.ServerActiveDurationSeconds != tt.wantDuration {
				t.Errorf("server active duration = %d, want %d", *details.ServerActiveDurationSeconds, tt.wantDuration)
			}
			if details.Decision == nil {
				t.Fatal("decision is nil")
			}
			if *details.Decision != tt.wantDecision {
				t.Errorf("decision = %q, want %q", *details.Decision, tt.wantDecision)
			}
			if details.RewardAmountKopecks != nil {
				t.Errorf("reward amount = %d, want nil", *details.RewardAmountKopecks)
			}

			var payoutCount int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM payouts WHERE activity_id = $1", activityID).Scan(&payoutCount); err != nil {
				t.Fatalf("count payouts: %v", err)
			}
			if tt.wantPayout && payoutCount != 1 {
				t.Fatalf("payout count = %d, want 1", payoutCount)
			}
			if !tt.wantPayout && payoutCount != 0 {
				t.Fatalf("payout count = %d, want 0", payoutCount)
			}

			if tt.wantPayout {
				var payoutStatus string
				var payoutAmount int64
				if err := pool.QueryRow(ctx, "SELECT status, amount_kopecks FROM payouts WHERE activity_id = $1", activityID).Scan(&payoutStatus, &payoutAmount); err != nil {
					t.Fatalf("read payout: %v", err)
				}
				if payoutStatus != string(domain.PayoutStatusPending) {
					t.Errorf("payout status = %q, want %q", payoutStatus, domain.PayoutStatusPending)
				}
				if payoutAmount != tt.wantPayoutAmount {
					t.Errorf("payout amount = %d, want %d", payoutAmount, tt.wantPayoutAmount)
				}
			}

			if err := processor.Execute(ctx, activityID); err == nil {
				t.Fatal("processing an already processed activity succeeded, want an error")
			}

			detailsAfterRetry, err := store.GetActivity(ctx, activityID)
			if err != nil {
				t.Fatalf("get activity after retry: %v", err)
			}
			if detailsAfterRetry.Status != tt.wantStatus {
				t.Errorf("status after retry = %q, want %q", detailsAfterRetry.Status, tt.wantStatus)
			}
			if detailsAfterRetry.RewardAmountKopecks != nil {
				t.Errorf("reward amount after retry = %d, want nil", *detailsAfterRetry.RewardAmountKopecks)
			}

			if err := pool.QueryRow(ctx, "SELECT count(*) FROM payouts WHERE activity_id = $1", activityID).Scan(&payoutCount); err != nil {
				t.Fatalf("count payouts after retry: %v", err)
			}
			if tt.wantPayout && payoutCount != 1 {
				t.Errorf("payout count after retry = %d, want 1", payoutCount)
			}
		})
	}
}

func TestActivityStoreSaveActivityResultNotFound(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer pool.Close()

	result := application.ActivityProcessingResult{
		Status:                      domain.ActivityStatusRejected,
		ServerActiveDurationSeconds: 60,
		Decision:                    domain.ActivityRejectedShort,
	}

	if err := NewActivityStore(pool).SaveActivityResult(ctx, uuid.New(), result); err == nil {
		t.Fatal("SaveActivityResult() error = nil, want an error")
	}
}
