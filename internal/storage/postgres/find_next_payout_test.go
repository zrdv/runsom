package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

func TestActivityStoreFindNextProcessablePayoutSupportsEveryProcessableStatus(t *testing.T) {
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
	statuses := []domain.PayoutStatus{
		domain.PayoutStatusPending,
		domain.PayoutStatusPrepared,
		domain.PayoutStatusProcessing,
	}

	for _, status := range statuses {
		t.Run(string(status), func(t *testing.T) {
			activityID := insertPayoutQueueTestRecord(t, ctx, pool, status, time.Now().Add(-time.Hour))

			got, err := store.FindNextProcessablePayout(ctx)
			if err != nil {
				t.Fatalf("find next processable payout: %v", err)
			}
			if got != activityID {
				t.Errorf("activity ID = %s, want %s", got, activityID)
			}
		})
	}
}

func TestActivityStoreFindNextProcessablePayoutSelectsEarliestDuePayout(t *testing.T) {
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

	now := time.Now()
	insertPayoutQueueTestRecord(t, ctx, pool, domain.PayoutStatusPending, now.Add(-time.Minute))
	want := insertPayoutQueueTestRecord(t, ctx, pool, domain.PayoutStatusPrepared, now.Add(-time.Hour))
	insertPayoutQueueTestRecord(t, ctx, pool, domain.PayoutStatusProcessing, now.Add(-30*time.Minute))
	insertPayoutQueueTestRecord(t, ctx, pool, domain.PayoutStatusPending, now.Add(time.Hour))
	insertPayoutQueueTestRecord(t, ctx, pool, domain.PayoutStatusSucceeded, now.Add(-2*time.Hour))
	insertPayoutQueueTestRecord(t, ctx, pool, domain.PayoutStatusNotPaid, now.Add(-3*time.Hour))

	got, err := NewActivityStore(pool).FindNextProcessablePayout(ctx)
	if err != nil {
		t.Fatalf("find next processable payout: %v", err)
	}
	if got != want {
		t.Errorf("activity ID = %s, want earliest due payout %s", got, want)
	}
}

func TestActivityStoreFindNextProcessablePayoutEmpty(t *testing.T) {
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

	now := time.Now()
	insertPayoutQueueTestRecord(t, ctx, pool, domain.PayoutStatusPending, now.Add(time.Hour))
	insertPayoutQueueTestRecord(t, ctx, pool, domain.PayoutStatusSucceeded, now.Add(-time.Hour))
	insertPayoutQueueTestRecord(t, ctx, pool, domain.PayoutStatusNotPaid, now.Add(-time.Hour))

	got, err := NewActivityStore(pool).FindNextProcessablePayout(ctx)
	if !errors.Is(err, application.ErrNoPayoutsToProcess) {
		t.Fatalf("error = %v, want ErrNoPayoutsToProcess", err)
	}
	if got != uuid.Nil {
		t.Errorf("activity ID = %s, want uuid.Nil", got)
	}
}

func insertPayoutQueueTestRecord(t *testing.T, ctx context.Context, pool *pgxpool.Pool, status domain.PayoutStatus, nextAttemptAt time.Time) uuid.UUID {
	t.Helper()

	activity := newPayoutTestActivity()
	if _, err := NewActivityStore(pool).CreateProcessingActivity(ctx, activity); err != nil {
		t.Fatalf("create processing activity: %v", err)
	}

	var (
		contractAmount *int64
		creditedAmount *int64
		requestID      *string
		paymentID      *string
		failureReason  *domain.PayoutFailureReason
		providerCode   *string
	)

	switch status {
	case domain.PayoutStatusPrepared, domain.PayoutStatusProcessing:
		contractAmount = payoutInt64Pointer(151500)
		requestID = payoutStringPointer("request-" + activity.ID.String())
	case domain.PayoutStatusSucceeded:
		contractAmount = payoutInt64Pointer(151500)
		creditedAmount = payoutInt64Pointer(150000)
		requestID = payoutStringPointer("request-" + activity.ID.String())
		paymentID = payoutStringPointer("payment-" + activity.ID.String())
	case domain.PayoutStatusNotPaid:
		failureReason = payoutFailureReasonPointer(domain.PayoutFailureProviderRefused)
		providerCode = payoutStringPointer("payment_refused")
	}

	_, err := pool.Exec(ctx, `
		INSERT INTO payouts (
			activity_id,
			status,
			amount_kopecks,
			contract_amount_kopecks,
			credited_amount_kopecks,
			request_id,
			payment_id,
			failure_reason,
			provider_error_code,
			next_attempt_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`, activity.ID, status, int64(150000), contractAmount, creditedAmount, requestID, paymentID, failureReason, providerCode, nextAttemptAt)
	if err != nil {
		t.Fatalf("insert payout: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()

		if _, err := pool.Exec(cleanupCtx, "DELETE FROM payouts WHERE activity_id = $1", activity.ID); err != nil {
			t.Errorf("delete test payout: %v", err)
		}
		if _, err := pool.Exec(cleanupCtx, "DELETE FROM activities WHERE id = $1", activity.ID); err != nil {
			t.Errorf("delete test activity: %v", err)
		}
	})

	return activity.ID
}
