package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

func TestActivityStoreGetActivity(t *testing.T) {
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
	activityID := uuid.New()
	startedAt := time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC)
	activity := domain.Activity{
		ID:         activityID,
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
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()

		if _, err := pool.Exec(cleanupCtx, "DELETE FROM activities WHERE id = $1", activityID); err != nil {
			t.Errorf("delete test activity: %v", err)
		}
	})

	receivedAt, err := store.CreateProcessingActivity(ctx, activity)
	if err != nil {
		t.Fatalf("create processing activity: %v", err)
	}

	details, err := store.GetActivity(ctx, activityID)
	if err != nil {
		t.Fatalf("get activity: %v", err)
	}

	if details.Activity.ID != activity.ID {
		t.Errorf("ID = %s, want %s", details.Activity.ID, activity.ID)
	}
	if !details.Activity.StartedAt.Equal(activity.StartedAt) {
		t.Errorf("StartedAt = %v, want %v", details.Activity.StartedAt, activity.StartedAt)
	}
	if !details.Activity.FinishedAt.Equal(activity.FinishedAt) {
		t.Errorf("FinishedAt = %v, want %v", details.Activity.FinishedAt, activity.FinishedAt)
	}
	if details.Activity.Steps != activity.Steps {
		t.Errorf("Steps = %d, want %d", details.Activity.Steps, activity.Steps)
	}
	if details.Activity.DeviceTimeZone != activity.DeviceTimeZone {
		t.Errorf("DeviceTimeZone = %q, want %q", details.Activity.DeviceTimeZone, activity.DeviceTimeZone)
	}
	if details.Activity.SchemaVersion != activity.SchemaVersion {
		t.Errorf("SchemaVersion = %d, want %d", details.Activity.SchemaVersion, activity.SchemaVersion)
	}
	if details.Status != domain.ActivityStatusProcessing {
		t.Errorf("Status = %q, want %q", details.Status, domain.ActivityStatusProcessing)
	}
	if !details.ReceivedAt.Equal(receivedAt) {
		t.Errorf("ReceivedAt = %v, want %v", details.ReceivedAt, receivedAt)
	}
	if details.ServerActiveDurationSeconds != nil {
		t.Errorf("ServerActiveDurationSeconds = %d, want nil", *details.ServerActiveDurationSeconds)
	}
	if details.Decision != nil {
		t.Errorf("Decision = %q, want nil", *details.Decision)
	}
	if details.RewardAmountKopecks != nil {
		t.Errorf("RewardAmountKopecks = %d, want nil", *details.RewardAmountKopecks)
	}

	if len(details.Activity.Pauses) != len(activity.Pauses) {
		t.Fatalf("Pauses count = %d, want %d", len(details.Activity.Pauses), len(activity.Pauses))
	}
	if !details.Activity.Pauses[0].StartedAt.Equal(activity.Pauses[0].StartedAt) {
		t.Errorf("Pause StartedAt = %v, want %v", details.Activity.Pauses[0].StartedAt, activity.Pauses[0].StartedAt)
	}
	if !details.Activity.Pauses[0].FinishedAt.Equal(activity.Pauses[0].FinishedAt) {
		t.Errorf("Pause FinishedAt = %v, want %v", details.Activity.Pauses[0].FinishedAt, activity.Pauses[0].FinishedAt)
	}
}

func TestActivityStoreGetActivityNotFound(t *testing.T) {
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

	details, err := NewActivityStore(pool).GetActivity(ctx, uuid.New())
	if err == nil {
		t.Fatal("GetActivity() error = nil, want ErrActivityNotFound")
	}
	if !errors.Is(err, application.ErrActivityNotFound) {
		t.Errorf("GetActivity() error = %v, want ErrActivityNotFound", err)
	}
	if details.Activity.ID != uuid.Nil {
		t.Errorf("returned activity ID = %s, want nil UUID", details.Activity.ID)
	}
}

func TestActivityStoreGetActivityIncludesPayout(t *testing.T) {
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

	tests := []struct {
		status            domain.PayoutStatus
		wantCredited      *int64
		wantFailureReason *domain.PayoutFailureReason
	}{
		{status: domain.PayoutStatusPending},
		{status: domain.PayoutStatusPrepared},
		{status: domain.PayoutStatusProcessing},
		{status: domain.PayoutStatusSucceeded, wantCredited: payoutInt64Pointer(150000)},
		{status: domain.PayoutStatusNotPaid, wantFailureReason: payoutFailureReasonPointer(domain.PayoutFailureProviderRefused)},
	}

	store := NewActivityStore(pool)
	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			activityID := insertPayoutQueueTestRecord(t, ctx, pool, tt.status, time.Now().Add(-time.Minute))

			details, err := store.GetActivity(ctx, activityID)
			if err != nil {
				t.Fatalf("get activity: %v", err)
			}
			if details.Payout == nil {
				t.Fatal("Payout = nil, want payout details")
			}
			if details.Payout.Status != tt.status {
				t.Errorf("payout status = %q, want %q", details.Payout.Status, tt.status)
			}
			if details.Payout.AmountKopecks != 150000 {
				t.Errorf("payout amount = %d, want 150000", details.Payout.AmountKopecks)
			}
			assertPayoutOptionalInt64(t, "credited amount", details.Payout.CreditedAmountKopecks, tt.wantCredited)
			assertPayoutFailureReason(t, details.Payout.FailureReason, tt.wantFailureReason)
		})
	}
}

func assertPayoutFailureReason(t *testing.T, got *domain.PayoutFailureReason, want *domain.PayoutFailureReason) {
	t.Helper()
	if got == nil || want == nil {
		if got != nil || want != nil {
			t.Errorf("failure reason = %v, want %v", got, want)
		}
		return
	}
	if *got != *want {
		t.Errorf("failure reason = %q, want %q", *got, *want)
	}
}
