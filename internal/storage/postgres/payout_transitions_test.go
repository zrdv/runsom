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

func TestActivityStoreMarkPayoutPrepared(t *testing.T) {
	ctx, pool := openPayoutTransitionTestDatabase(t)
	activityID := insertPayoutTransitionTestRecord(t, ctx, pool, domain.PayoutStatusPending)
	store := NewActivityStore(pool)

	if err := store.MarkPayoutPrepared(ctx, activityID, "request-prepared", 151500); err != nil {
		t.Fatalf("mark payout prepared: %v", err)
	}

	details := mustGetPayoutDetails(t, ctx, store, activityID)
	if details.Payout.Status != domain.PayoutStatusPrepared {
		t.Errorf("status = %q, want %q", details.Payout.Status, domain.PayoutStatusPrepared)
	}
	assertPayoutOptionalString(t, "request ID", details.RequestID, payoutStringPointer("request-prepared"))
	assertPayoutOptionalInt64(t, "contract amount", details.ContractAmountKopecks, payoutInt64Pointer(151500))
	if details.ProcessAttempts != 1 {
		t.Errorf("process attempts = %d, want 1", details.ProcessAttempts)
	}

	if err := store.MarkPayoutPrepared(ctx, activityID, "another-request", 151500); !errors.Is(err, application.ErrPayoutStateConflict) {
		t.Errorf("repeated transition error = %v, want ErrPayoutStateConflict", err)
	}
}

func TestActivityStoreMarkPayoutNotPaid(t *testing.T) {
	ctx, pool := openPayoutTransitionTestDatabase(t)

	for _, initialStatus := range []domain.PayoutStatus{
		domain.PayoutStatusPending,
		domain.PayoutStatusPrepared,
		domain.PayoutStatusProcessing,
	} {
		t.Run(string(initialStatus), func(t *testing.T) {
			activityID := insertPayoutTransitionTestRecord(t, ctx, pool, initialStatus)
			store := NewActivityStore(pool)

			err := store.MarkPayoutNotPaid(ctx, activityID, domain.PayoutFailureInsufficientFunds, "not_enough_funds")
			if err != nil {
				t.Fatalf("mark payout not paid: %v", err)
			}

			details := mustGetPayoutDetails(t, ctx, store, activityID)
			if details.Payout.Status != domain.PayoutStatusNotPaid {
				t.Errorf("status = %q, want %q", details.Payout.Status, domain.PayoutStatusNotPaid)
			}
			assertPayoutOptionalFailureReason(t, details.FailureReason, payoutFailureReasonPointer(domain.PayoutFailureInsufficientFunds))
			assertPayoutOptionalString(t, "provider error code", details.ProviderErrorCode, payoutStringPointer("not_enough_funds"))
			if details.PaymentID != nil || details.CreditedAmountKopecks != nil {
				t.Error("not-paid payout contains successful payment data")
			}
			if details.ProcessAttempts != 1 {
				t.Errorf("process attempts = %d, want 1", details.ProcessAttempts)
			}
		})
	}
}

func TestActivityStoreMarkPayoutSucceeded(t *testing.T) {
	ctx, pool := openPayoutTransitionTestDatabase(t)

	for _, initialStatus := range []domain.PayoutStatus{
		domain.PayoutStatusPrepared,
		domain.PayoutStatusProcessing,
	} {
		t.Run(string(initialStatus), func(t *testing.T) {
			activityID := insertPayoutTransitionTestRecord(t, ctx, pool, initialStatus)
			store := NewActivityStore(pool)

			if err := store.MarkPayoutSucceeded(ctx, activityID, "payment-success", 150000); err != nil {
				t.Fatalf("mark payout succeeded: %v", err)
			}

			details := mustGetPayoutDetails(t, ctx, store, activityID)
			if details.Payout.Status != domain.PayoutStatusSucceeded {
				t.Errorf("status = %q, want %q", details.Payout.Status, domain.PayoutStatusSucceeded)
			}
			assertPayoutOptionalString(t, "payment ID", details.PaymentID, payoutStringPointer("payment-success"))
			assertPayoutOptionalInt64(t, "credited amount", details.CreditedAmountKopecks, payoutInt64Pointer(150000))
			if details.FailureReason != nil || details.ProviderErrorCode != nil {
				t.Error("succeeded payout contains failure data")
			}
			if details.ProcessAttempts != 1 {
				t.Errorf("process attempts = %d, want 1", details.ProcessAttempts)
			}
		})
	}
}

func TestActivityStoreSchedulesPayoutRetries(t *testing.T) {
	ctx, pool := openPayoutTransitionTestDatabase(t)
	retryAfter := 2 * time.Minute

	t.Run("preparation", func(t *testing.T) {
		activityID := insertPayoutTransitionTestRecord(t, ctx, pool, domain.PayoutStatusPending)
		store := NewActivityStore(pool)
		startedAt := time.Now()

		if err := store.SchedulePayoutPreparationRetry(ctx, activityID, retryAfter); err != nil {
			t.Fatalf("schedule preparation retry: %v", err)
		}

		details := mustGetPayoutDetails(t, ctx, store, activityID)
		if details.Payout.Status != domain.PayoutStatusPending {
			t.Errorf("status = %q, want %q", details.Payout.Status, domain.PayoutStatusPending)
		}
		assertPayoutNextAttempt(t, details.NextAttemptAt, startedAt, retryAfter)
		if details.ProcessAttempts != 1 {
			t.Errorf("process attempts = %d, want 1", details.ProcessAttempts)
		}
	})

	for _, initialStatus := range []domain.PayoutStatus{
		domain.PayoutStatusPrepared,
		domain.PayoutStatusProcessing,
	} {
		t.Run("payment from "+string(initialStatus), func(t *testing.T) {
			activityID := insertPayoutTransitionTestRecord(t, ctx, pool, initialStatus)
			store := NewActivityStore(pool)
			startedAt := time.Now()

			if err := store.SchedulePayoutPaymentRetry(ctx, activityID, retryAfter); err != nil {
				t.Fatalf("schedule payment retry: %v", err)
			}

			details := mustGetPayoutDetails(t, ctx, store, activityID)
			if details.Payout.Status != domain.PayoutStatusProcessing {
				t.Errorf("status = %q, want %q", details.Payout.Status, domain.PayoutStatusProcessing)
			}
			if details.RequestID == nil {
				t.Fatal("request ID is nil after scheduling payment retry")
			}
			assertPayoutNextAttempt(t, details.NextAttemptAt, startedAt, retryAfter)
			if details.ProcessAttempts != 1 {
				t.Errorf("process attempts = %d, want 1", details.ProcessAttempts)
			}
		})
	}
}

func TestActivityStoreRejectsInvalidPayoutTransitions(t *testing.T) {
	ctx, pool := openPayoutTransitionTestDatabase(t)
	store := NewActivityStore(pool)

	tests := []struct {
		name   string
		status domain.PayoutStatus
		act    func(uuid.UUID) error
	}{
		{
			name:   "prepare already prepared payout",
			status: domain.PayoutStatusPrepared,
			act: func(activityID uuid.UUID) error {
				return store.MarkPayoutPrepared(ctx, activityID, "new-request", 151500)
			},
		},
		{
			name:   "succeed pending payout",
			status: domain.PayoutStatusPending,
			act: func(activityID uuid.UUID) error {
				return store.MarkPayoutSucceeded(ctx, activityID, "payment", 150000)
			},
		},
		{
			name:   "schedule preparation retry after preparation",
			status: domain.PayoutStatusPrepared,
			act: func(activityID uuid.UUID) error {
				return store.SchedulePayoutPreparationRetry(ctx, activityID, time.Minute)
			},
		},
		{
			name:   "schedule payment retry before preparation",
			status: domain.PayoutStatusPending,
			act: func(activityID uuid.UUID) error {
				return store.SchedulePayoutPaymentRetry(ctx, activityID, time.Minute)
			},
		},
		{
			name:   "change succeeded payout to not paid",
			status: domain.PayoutStatusSucceeded,
			act: func(activityID uuid.UUID) error {
				return store.MarkPayoutNotPaid(ctx, activityID, domain.PayoutFailureProviderRefused, "payment_refused")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			activityID := insertPayoutTransitionTestRecord(t, ctx, pool, tt.status)
			if err := tt.act(activityID); !errors.Is(err, application.ErrPayoutStateConflict) {
				t.Errorf("transition error = %v, want ErrPayoutStateConflict", err)
			}
		})
	}
}

func TestPayoutStateInvariantRejectsInvalidCombination(t *testing.T) {
	ctx, pool := openPayoutTransitionTestDatabase(t)
	activityID := insertPayoutTransitionTestRecord(t, ctx, pool, domain.PayoutStatusPending)

	_, err := pool.Exec(ctx, "UPDATE payouts SET status = $2 WHERE activity_id = $1", activityID, domain.PayoutStatusSucceeded)
	if err == nil {
		t.Fatal("invalid direct status update succeeded, want database constraint error")
	}

	details := mustGetPayoutDetails(t, ctx, NewActivityStore(pool), activityID)
	if details.Payout.Status != domain.PayoutStatusPending {
		t.Errorf("status after rejected update = %q, want %q", details.Payout.Status, domain.PayoutStatusPending)
	}
}

func openPayoutTransitionTestDatabase(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)

	pool, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(pool.Close)

	return ctx, pool
}

func insertPayoutTransitionTestRecord(t *testing.T, ctx context.Context, pool *pgxpool.Pool, status domain.PayoutStatus) uuid.UUID {
	t.Helper()

	activity := newPayoutTestActivity()
	cleanupPayoutTestData(t, pool, activity.ID)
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
			provider_error_code
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, activity.ID, status, int64(150000), contractAmount, creditedAmount, requestID, paymentID, failureReason, providerCode)
	if err != nil {
		t.Fatalf("insert payout: %v", err)
	}

	return activity.ID
}

func mustGetPayoutDetails(t *testing.T, ctx context.Context, store *ActivityStore, activityID uuid.UUID) application.PayoutDetails {
	t.Helper()
	details, err := store.GetPayout(ctx, activityID)
	if err != nil {
		t.Fatalf("get payout: %v", err)
	}
	return details
}

func assertPayoutNextAttempt(t *testing.T, got time.Time, startedAt time.Time, retryAfter time.Duration) {
	t.Helper()
	earliest := startedAt.Add(retryAfter - time.Second)
	latest := time.Now().Add(retryAfter + time.Second)
	if got.Before(earliest) || got.After(latest) {
		t.Errorf("next attempt at = %v, want between %v and %v", got, earliest, latest)
	}
}
