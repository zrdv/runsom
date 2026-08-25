package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

type fakeActivityReader struct {
	details ActivityDetails
	err     error
}

func (f fakeActivityReader) GetActivity(context.Context, uuid.UUID) (ActivityDetails, error) {
	return f.details, f.err
}

func TestGetActivityAddsUserOutcome(t *testing.T) {
	creditedAmount := int64(150000)
	activityID := uuid.New()
	reader := fakeActivityReader{details: ActivityDetails{
		Activity: domain.Activity{ID: activityID},
		Status:   domain.ActivityStatusAccepted,
		Payout: &ActivityPayoutDetails{
			Status:                domain.PayoutStatusSucceeded,
			AmountKopecks:         150000,
			CreditedAmountKopecks: &creditedAmount,
		},
	}}

	details, err := NewGetActivity(reader).Execute(context.Background(), activityID)
	if err != nil {
		t.Fatalf("get activity: %v", err)
	}
	if details.Outcome != ActivityOutcomePaid || details.Simulated {
		t.Errorf("outcome = %q simulated=%t, want paid real activity", details.Outcome, details.Simulated)
	}
}
