package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

type fakeProcessPayoutStore struct {
	details PayoutDetails
	getErr  error
	saveErr error

	operation         string
	activityID        uuid.UUID
	requestID         string
	contractAmount    int64
	paymentID         string
	creditedAmount    int64
	failureReason     domain.PayoutFailureReason
	providerErrorCode string
	retryAfter        time.Duration
}

func (f *fakeProcessPayoutStore) GetPayout(context.Context, uuid.UUID) (PayoutDetails, error) {
	return f.details, f.getErr
}

func (f *fakeProcessPayoutStore) MarkPayoutPrepared(_ context.Context, activityID uuid.UUID, requestID string, contractAmountKopecks int64) error {
	f.operation = "prepared"
	f.activityID = activityID
	f.requestID = requestID
	f.contractAmount = contractAmountKopecks
	return f.saveErr
}

func (f *fakeProcessPayoutStore) MarkPayoutNotPaid(_ context.Context, activityID uuid.UUID, failureReason domain.PayoutFailureReason, providerErrorCode string) error {
	f.operation = "not_paid"
	f.activityID = activityID
	f.failureReason = failureReason
	f.providerErrorCode = providerErrorCode
	return f.saveErr
}

func (f *fakeProcessPayoutStore) MarkPayoutSucceeded(_ context.Context, activityID uuid.UUID, paymentID string, creditedAmountKopecks int64) error {
	f.operation = "succeeded"
	f.activityID = activityID
	f.paymentID = paymentID
	f.creditedAmount = creditedAmountKopecks
	return f.saveErr
}

func (f *fakeProcessPayoutStore) SchedulePayoutPreparationRetry(_ context.Context, activityID uuid.UUID, retryAfter time.Duration) error {
	f.operation = "retry_preparation"
	f.activityID = activityID
	f.retryAfter = retryAfter
	return f.saveErr
}

func (f *fakeProcessPayoutStore) SchedulePayoutPaymentRetry(_ context.Context, activityID uuid.UUID, retryAfter time.Duration) error {
	f.operation = "retry_payment"
	f.activityID = activityID
	f.retryAfter = retryAfter
	return f.saveErr
}

type fakePayoutProvider struct {
	prepareResult PreparePayoutResult
	prepareErr    error
	payResult     PayPayoutResult
	payErr        error

	prepareCalled bool
	payCalled     bool
	activityID    uuid.UUID
	amountKopecks int64
	requestID     string
}

func (f *fakePayoutProvider) PreparePayout(_ context.Context, activityID uuid.UUID, amountKopecks int64) (PreparePayoutResult, error) {
	f.prepareCalled = true
	f.activityID = activityID
	f.amountKopecks = amountKopecks
	return f.prepareResult, f.prepareErr
}

func (f *fakePayoutProvider) PayPayout(_ context.Context, requestID string) (PayPayoutResult, error) {
	f.payCalled = true
	f.requestID = requestID
	return f.payResult, f.payErr
}

func TestProcessPayoutPreparesPendingPayout(t *testing.T) {
	activityID := uuid.New()
	store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusPending, nil)}
	provider := &fakePayoutProvider{prepareResult: PreparePayoutResult{
		Status:                PreparePayoutStatusSuccess,
		RequestID:             "request-123",
		ContractAmountKopecks: 151500,
	}}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
	if !provider.prepareCalled || provider.payCalled {
		t.Fatalf("provider calls: prepare=%t pay=%t, want prepare only", provider.prepareCalled, provider.payCalled)
	}
	if provider.activityID != activityID || provider.amountKopecks != 150000 {
		t.Errorf("prepare arguments = (%s, %d), want (%s, 150000)", provider.activityID, provider.amountKopecks, activityID)
	}
	if store.operation != "prepared" {
		t.Fatalf("store operation = %q, want prepared", store.operation)
	}
	if store.activityID != activityID || store.requestID != "request-123" || store.contractAmount != 151500 {
		t.Errorf("prepared values = (%s, %q, %d)", store.activityID, store.requestID, store.contractAmount)
	}
}

func TestProcessPayoutHandlesPreparationRefusal(t *testing.T) {
	activityID := uuid.New()
	store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusPending, nil)}
	provider := &fakePayoutProvider{prepareResult: PreparePayoutResult{
		Status:            PreparePayoutStatusRefused,
		FailureReason:     domain.PayoutFailureInsufficientFunds,
		ProviderErrorCode: "not_enough_funds",
	}}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
	if store.operation != "not_paid" {
		t.Fatalf("store operation = %q, want not_paid", store.operation)
	}
	if store.failureReason != domain.PayoutFailureInsufficientFunds || store.providerErrorCode != "not_enough_funds" {
		t.Errorf("failure = (%q, %q)", store.failureReason, store.providerErrorCode)
	}
}

func TestProcessPayoutRetriesRetryablePreparationRefusal(t *testing.T) {
	activityID := uuid.New()
	store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusPending, nil)}
	provider := &fakePayoutProvider{prepareResult: PreparePayoutResult{
		Status:            PreparePayoutStatusRefused,
		ProviderErrorCode: "technical_error",
		Retryable:         true,
	}}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
	assertPayoutRetry(t, store, "retry_preparation", defaultPayoutRetryDelay)
}

func TestProcessPayoutSchedulesPreparationRetryAfterProviderError(t *testing.T) {
	activityID := uuid.New()
	wantErr := errors.New("provider unavailable")
	store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusPending, nil)}
	provider := &fakePayoutProvider{prepareErr: wantErr}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if !errors.Is(err, wantErr) {
		t.Errorf("Execute() error = %v, want provider error", err)
	}
	if !errors.Is(err, ErrPayoutRetryScheduled) {
		t.Errorf("Execute() error = %v, want ErrPayoutRetryScheduled", err)
	}
	assertPayoutRetry(t, store, "retry_preparation", defaultPayoutRetryDelay)
}

func TestProcessPayoutSchedulesPreparationRetryForMalformedSuccess(t *testing.T) {
	activityID := uuid.New()
	store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusPending, nil)}
	provider := &fakePayoutProvider{prepareResult: PreparePayoutResult{
		Status:                PreparePayoutStatusSuccess,
		ContractAmountKopecks: 151500,
	}}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if err == nil || !strings.Contains(err.Error(), "empty request ID") {
		t.Errorf("Execute() error = %v, want malformed response error", err)
	}
	if !errors.Is(err, ErrPayoutRetryScheduled) {
		t.Errorf("Execute() error = %v, want ErrPayoutRetryScheduled", err)
	}
	assertPayoutRetry(t, store, "retry_preparation", defaultPayoutRetryDelay)
}

func TestProcessPayoutPaysPreparedPayout(t *testing.T) {
	activityID := uuid.New()
	requestID := "request-123"
	store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusPrepared, &requestID)}
	provider := &fakePayoutProvider{payResult: PayPayoutResult{
		Status:                PayPayoutStatusSuccess,
		PaymentID:             "payment-456",
		CreditedAmountKopecks: 150000,
	}}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
	if provider.prepareCalled || !provider.payCalled {
		t.Fatalf("provider calls: prepare=%t pay=%t, want pay only", provider.prepareCalled, provider.payCalled)
	}
	if provider.requestID != requestID {
		t.Errorf("PayPayout() request ID = %q, want %q", provider.requestID, requestID)
	}
	if store.operation != "succeeded" || store.paymentID != "payment-456" || store.creditedAmount != 150000 {
		t.Errorf("succeeded values = operation %q, payment %q, credited %d", store.operation, store.paymentID, store.creditedAmount)
	}
}

func TestProcessPayoutHandlesPaymentRefusal(t *testing.T) {
	activityID := uuid.New()
	requestID := "request-123"
	store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusPrepared, &requestID)}
	provider := &fakePayoutProvider{payResult: PayPayoutResult{
		Status:            PayPayoutStatusRefused,
		FailureReason:     domain.PayoutFailureInsufficientFunds,
		ProviderErrorCode: "not_enough_funds",
	}}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if err != nil {
		t.Fatalf("Execute() error = %v, want nil", err)
	}
	if store.operation != "not_paid" || store.failureReason != domain.PayoutFailureInsufficientFunds {
		t.Errorf("refusal values = operation %q, reason %q", store.operation, store.failureReason)
	}
}

func TestProcessPayoutSchedulesPaymentRetry(t *testing.T) {
	activityID := uuid.New()
	requestID := "request-123"

	tests := []struct {
		name       string
		status     PayPayoutStatus
		retryAfter time.Duration
		wantDelay  time.Duration
	}{
		{name: "in progress uses provider delay", status: PayPayoutStatusInProgress, retryAfter: 45 * time.Second, wantDelay: 45 * time.Second},
		{name: "unknown uses default delay", status: PayPayoutStatusUnknown, wantDelay: defaultPayoutRetryDelay},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusProcessing, &requestID)}
			provider := &fakePayoutProvider{payResult: PayPayoutResult{Status: tt.status, RetryAfter: tt.retryAfter}}

			err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

			if err != nil {
				t.Fatalf("Execute() error = %v, want nil", err)
			}
			assertPayoutRetry(t, store, "retry_payment", tt.wantDelay)
		})
	}
}

func TestProcessPayoutSchedulesPaymentRetryAfterProviderError(t *testing.T) {
	activityID := uuid.New()
	requestID := "request-123"
	wantErr := errors.New("payment timeout")
	store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusPrepared, &requestID)}
	provider := &fakePayoutProvider{payErr: wantErr}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if !errors.Is(err, wantErr) {
		t.Errorf("Execute() error = %v, want provider error", err)
	}
	if !errors.Is(err, ErrPayoutRetryScheduled) {
		t.Errorf("Execute() error = %v, want ErrPayoutRetryScheduled", err)
	}
	assertPayoutRetry(t, store, "retry_payment", defaultPayoutRetryDelay)
}

func TestProcessPayoutSchedulesPaymentRetryForMalformedSuccess(t *testing.T) {
	activityID := uuid.New()
	requestID := "request-123"
	store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusProcessing, &requestID)}
	provider := &fakePayoutProvider{payResult: PayPayoutResult{
		Status:                PayPayoutStatusSuccess,
		PaymentID:             "payment-456",
		CreditedAmountKopecks: 149999,
		RetryAfter:            30 * time.Second,
	}}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if err == nil || !strings.Contains(err.Error(), "credited amount differs") {
		t.Errorf("Execute() error = %v, want malformed response error", err)
	}
	if !errors.Is(err, ErrPayoutRetryScheduled) {
		t.Errorf("Execute() error = %v, want ErrPayoutRetryScheduled", err)
	}
	assertPayoutRetry(t, store, "retry_payment", 30*time.Second)
}

func TestProcessPayoutReturnsTransitionError(t *testing.T) {
	activityID := uuid.New()
	wantErr := errors.New("save transition failed")
	store := &fakeProcessPayoutStore{
		details: newProcessPayoutDetails(activityID, domain.PayoutStatusPending, nil),
		saveErr: wantErr,
	}
	provider := &fakePayoutProvider{prepareResult: PreparePayoutResult{
		Status:                PreparePayoutStatusSuccess,
		RequestID:             "request-123",
		ContractAmountKopecks: 151500,
	}}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if !errors.Is(err, wantErr) {
		t.Errorf("Execute() error = %v, want transition error", err)
	}
}

func TestProcessPayoutRejectsPaymentWithoutRequestID(t *testing.T) {
	activityID := uuid.New()
	store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusPrepared, nil)}
	provider := &fakePayoutProvider{}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if err == nil || !strings.Contains(err.Error(), "requires request ID") {
		t.Errorf("Execute() error = %v, want request ID error", err)
	}
	if provider.payCalled {
		t.Error("PayPayout() was called without request ID")
	}
	if store.operation != "" {
		t.Errorf("store operation = %q, want none", store.operation)
	}
}

func TestProcessPayoutReturnsGetAndStateErrors(t *testing.T) {
	activityID := uuid.New()
	wantErr := errors.New("get payout failed")

	t.Run("get error", func(t *testing.T) {
		store := &fakeProcessPayoutStore{getErr: wantErr}
		err := NewProcessPayout(store, &fakePayoutProvider{}, nil).Execute(context.Background(), activityID)
		if !errors.Is(err, wantErr) {
			t.Errorf("Execute() error = %v, want get error", err)
		}
	})

	t.Run("terminal status", func(t *testing.T) {
		store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusSucceeded, nil)}
		err := NewProcessPayout(store, &fakePayoutProvider{}, nil).Execute(context.Background(), activityID)
		if err == nil || !strings.Contains(err.Error(), "not processable") {
			t.Errorf("Execute() error = %v, want state error", err)
		}
	})
}

func TestProcessPayoutJoinsProviderAndRetryErrors(t *testing.T) {
	activityID := uuid.New()
	providerErr := errors.New("provider unavailable")
	storeErr := errors.New("database unavailable")
	store := &fakeProcessPayoutStore{
		details: newProcessPayoutDetails(activityID, domain.PayoutStatusPending, nil),
		saveErr: storeErr,
	}
	provider := &fakePayoutProvider{prepareErr: providerErr}

	err := NewProcessPayout(store, provider, nil).Execute(context.Background(), activityID)

	if !errors.Is(err, providerErr) || !errors.Is(err, storeErr) {
		t.Errorf("Execute() error = %v, want both provider and store errors", err)
	}
	if errors.Is(err, ErrPayoutRetryScheduled) {
		t.Errorf("Execute() error = %v, retry was not safely scheduled", err)
	}
}

func newProcessPayoutDetails(activityID uuid.UUID, status domain.PayoutStatus, requestID *string) PayoutDetails {
	return PayoutDetails{
		Payout: domain.Payout{
			ActivityID:    activityID,
			Status:        status,
			AmountKopecks: 150000,
		},
		RequestID: requestID,
	}
}

func assertPayoutRetry(t *testing.T, store *fakeProcessPayoutStore, operation string, retryAfter time.Duration) {
	t.Helper()
	if store.operation != operation {
		t.Errorf("store operation = %q, want %q", store.operation, operation)
	}
	if store.retryAfter != retryAfter {
		t.Errorf("retry delay = %v, want %v", store.retryAfter, retryAfter)
	}
}
