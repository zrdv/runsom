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

func TestActivityStoreGetPayout(t *testing.T) {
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

	nextAttemptAt := time.Date(2026, time.August, 23, 12, 30, 0, 0, time.UTC)
	createdAt := time.Date(2026, time.August, 23, 12, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(5 * time.Minute)

	tests := []struct {
		name                  string
		status                domain.PayoutStatus
		contractAmountKopecks *int64
		creditedAmountKopecks *int64
		requestID             *string
		paymentID             *string
		failureReason         *domain.PayoutFailureReason
		providerErrorCode     *string
		processAttempts       int
	}{
		{
			name:   "pending payout has no provider data",
			status: domain.PayoutStatusPending,
		},
		{
			name:                  "succeeded payout contains provider result",
			status:                domain.PayoutStatusSucceeded,
			contractAmountKopecks: payoutInt64Pointer(151500),
			creditedAmountKopecks: payoutInt64Pointer(150000),
			requestID:             payoutStringPointer("request-success"),
			paymentID:             payoutStringPointer("payment-success"),
			processAttempts:       2,
		},
		{
			name:                  "not paid payout contains failure details",
			status:                domain.PayoutStatusNotPaid,
			contractAmountKopecks: payoutInt64Pointer(151500),
			requestID:             payoutStringPointer("request-refused"),
			failureReason:         payoutFailureReasonPointer(domain.PayoutFailureInsufficientFunds),
			providerErrorCode:     payoutStringPointer("not_enough_funds"),
			processAttempts:       2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			activity := newPayoutTestActivity()
			cleanupPayoutTestData(t, pool, activity.ID)

			if _, err := NewActivityStore(pool).CreateProcessingActivity(ctx, activity); err != nil {
				t.Fatalf("create processing activity: %v", err)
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
					process_attempts,
					next_attempt_at,
					created_at,
					updated_at
				)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			`,
				activity.ID,
				tt.status,
				int64(150000),
				tt.contractAmountKopecks,
				tt.creditedAmountKopecks,
				tt.requestID,
				tt.paymentID,
				tt.failureReason,
				tt.providerErrorCode,
				tt.processAttempts,
				nextAttemptAt,
				createdAt,
				updatedAt,
			)
			if err != nil {
				t.Fatalf("insert payout: %v", err)
			}

			got, err := NewActivityStore(pool).GetPayout(ctx, activity.ID)
			if err != nil {
				t.Fatalf("get payout: %v", err)
			}

			if got.Payout.ActivityID != activity.ID {
				t.Errorf("activity ID = %s, want %s", got.Payout.ActivityID, activity.ID)
			}
			if got.Payout.Status != tt.status {
				t.Errorf("status = %q, want %q", got.Payout.Status, tt.status)
			}
			if got.Payout.AmountKopecks != 150000 {
				t.Errorf("amount = %d, want 150000", got.Payout.AmountKopecks)
			}
			assertPayoutOptionalInt64(t, "contract amount", got.ContractAmountKopecks, tt.contractAmountKopecks)
			assertPayoutOptionalInt64(t, "credited amount", got.CreditedAmountKopecks, tt.creditedAmountKopecks)
			assertPayoutOptionalString(t, "request ID", got.RequestID, tt.requestID)
			assertPayoutOptionalString(t, "payment ID", got.PaymentID, tt.paymentID)
			assertPayoutOptionalFailureReason(t, got.FailureReason, tt.failureReason)
			assertPayoutOptionalString(t, "provider error code", got.ProviderErrorCode, tt.providerErrorCode)

			if got.ProcessAttempts != tt.processAttempts {
				t.Errorf("process attempts = %d, want %d", got.ProcessAttempts, tt.processAttempts)
			}
			if !got.NextAttemptAt.Equal(nextAttemptAt) {
				t.Errorf("next attempt at = %v, want %v", got.NextAttemptAt, nextAttemptAt)
			}
			if !got.CreatedAt.Equal(createdAt) {
				t.Errorf("created at = %v, want %v", got.CreatedAt, createdAt)
			}
			if !got.UpdatedAt.Equal(updatedAt) {
				t.Errorf("updated at = %v, want %v", got.UpdatedAt, updatedAt)
			}
		})
	}
}

func TestActivityStoreGetPayoutNotFound(t *testing.T) {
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

	activityID := uuid.New()
	got, err := NewActivityStore(pool).GetPayout(ctx, activityID)

	if !errors.Is(err, application.ErrPayoutNotFound) {
		t.Errorf("error = %v, want ErrPayoutNotFound", err)
	}
	if got != (application.PayoutDetails{}) {
		t.Errorf("details = %+v, want zero value", got)
	}
}

func payoutInt64Pointer(value int64) *int64 {
	return &value
}

func payoutStringPointer(value string) *string {
	return &value
}

func payoutFailureReasonPointer(value domain.PayoutFailureReason) *domain.PayoutFailureReason {
	return &value
}

func assertPayoutOptionalInt64(t *testing.T, name string, got *int64, want *int64) {
	t.Helper()

	if want == nil {
		if got != nil {
			t.Errorf("%s = %d, want nil", name, *got)
		}
		return
	}
	if got == nil {
		t.Errorf("%s = nil, want %d", name, *want)
		return
	}
	if *got != *want {
		t.Errorf("%s = %d, want %d", name, *got, *want)
	}
}

func assertPayoutOptionalString(t *testing.T, name string, got *string, want *string) {
	t.Helper()

	if want == nil {
		if got != nil {
			t.Errorf("%s = %q, want nil", name, *got)
		}
		return
	}
	if got == nil {
		t.Errorf("%s = nil, want %q", name, *want)
		return
	}
	if *got != *want {
		t.Errorf("%s = %q, want %q", name, *got, *want)
	}
}

func assertPayoutOptionalFailureReason(t *testing.T, got *domain.PayoutFailureReason, want *domain.PayoutFailureReason) {
	t.Helper()

	if want == nil {
		if got != nil {
			t.Errorf("failure reason = %q, want nil", *got)
		}
		return
	}
	if got == nil {
		t.Errorf("failure reason = nil, want %q", *want)
		return
	}
	if *got != *want {
		t.Errorf("failure reason = %q, want %q", *got, *want)
	}
}
