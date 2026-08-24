package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

func TestActivityStoreAcceptActivityAndCreatePayout(t *testing.T) {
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
	activity := newPayoutTestActivity()
	cleanupPayoutTestData(t, pool, activity.ID)

	if _, err := store.CreateProcessingActivity(ctx, activity); err != nil {
		t.Fatalf("create processing activity: %v", err)
	}

	result := application.ActivityProcessingResult{
		Status:                      domain.ActivityStatusAccepted,
		ServerActiveDurationSeconds: 5700,
		Decision:                    domain.ActivityAccepted,
	}
	payout := domain.Payout{
		ActivityID:    activity.ID,
		Status:        domain.PayoutStatusPending,
		AmountKopecks: 150000,
	}

	if err := store.AcceptActivityAndCreatePayout(ctx, activity.ID, result, payout); err != nil {
		t.Fatalf("accept activity and create payout: %v", err)
	}

	var (
		activityStatus  string
		decision        string
		serverDuration  int64
		rewardIsNull    bool
		payoutStatus    string
		payoutAmount    int64
		payoutRequestID *string
		payoutPaymentID *string
	)

	err = pool.QueryRow(ctx, `
		SELECT
			a.status,
			a.decision,
			a.server_active_duration_seconds,
			a.reward_amount_kopecks IS NULL,
			p.status,
			p.amount_kopecks,
			p.request_id,
			p.payment_id
		FROM activities a
		JOIN payouts p ON p.activity_id = a.id
		WHERE a.id = $1
	`, activity.ID).Scan(
		&activityStatus,
		&decision,
		&serverDuration,
		&rewardIsNull,
		&payoutStatus,
		&payoutAmount,
		&payoutRequestID,
		&payoutPaymentID,
	)
	if err != nil {
		t.Fatalf("read accepted activity and payout: %v", err)
	}

	if activityStatus != string(domain.ActivityStatusAccepted) {
		t.Errorf("activity status = %q, want %q", activityStatus, domain.ActivityStatusAccepted)
	}
	if decision != string(domain.ActivityAccepted) {
		t.Errorf("decision = %q, want %q", decision, domain.ActivityAccepted)
	}
	if serverDuration != result.ServerActiveDurationSeconds {
		t.Errorf("server duration = %d, want %d", serverDuration, result.ServerActiveDurationSeconds)
	}
	if !rewardIsNull {
		t.Error("reward_amount_kopecks is not NULL")
	}
	if payoutStatus != string(domain.PayoutStatusPending) {
		t.Errorf("payout status = %q, want %q", payoutStatus, domain.PayoutStatusPending)
	}
	if payoutAmount != payout.AmountKopecks {
		t.Errorf("payout amount = %d, want %d", payoutAmount, payout.AmountKopecks)
	}
	if payoutRequestID != nil {
		t.Errorf("request_id = %q, want nil", *payoutRequestID)
	}
	if payoutPaymentID != nil {
		t.Errorf("payment_id = %q, want nil", *payoutPaymentID)
	}

	if err := store.AcceptActivityAndCreatePayout(ctx, activity.ID, result, payout); err == nil {
		t.Fatal("accepting an already accepted activity succeeded, want an error")
	}

	var payoutCount int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM payouts WHERE activity_id = $1", activity.ID).Scan(&payoutCount); err != nil {
		t.Fatalf("count payouts after retry: %v", err)
	}
	if payoutCount != 1 {
		t.Errorf("payout count after retry = %d, want 1", payoutCount)
	}
}

func TestActivityStoreAcceptActivityAndCreatePayoutRollsBack(t *testing.T) {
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
	activity := newPayoutTestActivity()
	cleanupPayoutTestData(t, pool, activity.ID)

	if _, err := store.CreateProcessingActivity(ctx, activity); err != nil {
		t.Fatalf("create processing activity: %v", err)
	}

	result := application.ActivityProcessingResult{
		Status:                      domain.ActivityStatusAccepted,
		ServerActiveDurationSeconds: 5700,
		Decision:                    domain.ActivityAccepted,
	}
	payout := domain.Payout{
		ActivityID:    activity.ID,
		Status:        domain.PayoutStatusPending,
		AmountKopecks: 0,
	}

	if err := store.AcceptActivityAndCreatePayout(ctx, activity.ID, result, payout); err == nil {
		t.Fatal("accepting activity with invalid payout succeeded, want an error")
	}

	var (
		activityStatus string
		durationIsNull bool
		decisionIsNull bool
		rewardIsNull   bool
	)
	err = pool.QueryRow(ctx, `
		SELECT
			status,
			server_active_duration_seconds IS NULL,
			decision IS NULL,
			reward_amount_kopecks IS NULL
		FROM activities
		WHERE id = $1
	`, activity.ID).Scan(&activityStatus, &durationIsNull, &decisionIsNull, &rewardIsNull)
	if err != nil {
		t.Fatalf("read activity after rollback: %v", err)
	}

	if activityStatus != string(domain.ActivityStatusProcessing) {
		t.Errorf("activity status after rollback = %q, want %q", activityStatus, domain.ActivityStatusProcessing)
	}
	if !durationIsNull {
		t.Error("server_active_duration_seconds is not NULL after rollback")
	}
	if !decisionIsNull {
		t.Error("decision is not NULL after rollback")
	}
	if !rewardIsNull {
		t.Error("reward_amount_kopecks is not NULL after rollback")
	}

	var payoutCount int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM payouts WHERE activity_id = $1", activity.ID).Scan(&payoutCount); err != nil {
		t.Fatalf("count payouts after rollback: %v", err)
	}
	if payoutCount != 0 {
		t.Errorf("payout count after rollback = %d, want 0", payoutCount)
	}
}

func newPayoutTestActivity() domain.Activity {
	startedAt := time.Date(2026, time.August, 23, 8, 0, 0, 0, time.UTC)

	return domain.Activity{
		ID:             uuid.New(),
		StartedAt:      startedAt,
		FinishedAt:     startedAt.Add(100 * time.Minute),
		Steps:          8420,
		Pauses:         []domain.Pause{},
		DeviceTimeZone: "Europe/Moscow",
		SchemaVersion:  1,
	}
}

func cleanupPayoutTestData(t *testing.T, pool *pgxpool.Pool, activityID uuid.UUID) {
	t.Helper()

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
}
