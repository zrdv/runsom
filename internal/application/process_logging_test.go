package application

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

func TestProcessPayoutLogsSuccessWithoutProviderIdentifiers(t *testing.T) {
	activityID := uuid.New()
	requestID := "secret-request-id"
	paymentID := "secret-payment-id"
	store := &fakeProcessPayoutStore{details: newProcessPayoutDetails(activityID, domain.PayoutStatusPrepared, &requestID)}
	provider := &fakePayoutProvider{payResult: PayPayoutResult{
		Status:                PayPayoutStatusSuccess,
		PaymentID:             paymentID,
		CreditedAmountKopecks: 150000,
	}}
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))

	err := NewProcessPayout(store, provider, logger).Execute(context.Background(), activityID)

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if strings.Contains(output.String(), requestID) || strings.Contains(output.String(), paymentID) {
		t.Fatal("structured log exposes a provider identifier")
	}

	var record map[string]any
	if err := json.Unmarshal(output.Bytes(), &record); err != nil {
		t.Fatalf("decode JSON log: %v; output = %q", err, output.String())
	}
	if record["msg"] != "payout succeeded" || record["payout_status"] != string(domain.PayoutStatusSucceeded) {
		t.Errorf("record = %v, want succeeded payout", record)
	}
	if record["activity_id"] != activityID.String() || record["credited_amount_kopecks"] != float64(150000) {
		t.Errorf("record attributes = %v", record)
	}
}
