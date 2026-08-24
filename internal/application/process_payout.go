package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

const defaultPayoutRetryDelay = time.Minute

// ProcessPayoutStore сохраняет только допустимые переходы состояния выплаты.
// Каждый метод должен условно обновлять ожидаемый исходный статус, чтобы
// устаревший или повторный вызов не мог перезаписать завершённую выплату.
type ProcessPayoutStore interface {
	PayoutReader
	MarkPayoutPrepared(context.Context, uuid.UUID, string, int64) error
	MarkPayoutNotPaid(context.Context, uuid.UUID, domain.PayoutFailureReason, string) error
	MarkPayoutSucceeded(context.Context, uuid.UUID, string, int64) error
	SchedulePayoutPreparationRetry(context.Context, uuid.UUID, time.Duration) error
	SchedulePayoutPaymentRetry(context.Context, uuid.UUID, time.Duration) error
}

// ProcessPayout выполняет ровно один внешний шаг выплаты за один вызов.
// Состояние шага сохраняется в PostgreSQL, поэтому обработка переживает
// перезапуск и никогда не создаёт новый платёж после получения request_id.
type ProcessPayout struct {
	payouts  ProcessPayoutStore
	provider PayoutProvider
}

func NewProcessPayout(payouts ProcessPayoutStore, provider PayoutProvider) ProcessPayout {
	return ProcessPayout{
		payouts:  payouts,
		provider: provider,
	}
}

func (uc ProcessPayout) Execute(ctx context.Context, activityID uuid.UUID) error {
	details, err := uc.payouts.GetPayout(ctx, activityID)
	if err != nil {
		return err
	}

	switch details.Payout.Status {
	case domain.PayoutStatusPending:
		return uc.preparePayout(ctx, details)
	case domain.PayoutStatusPrepared, domain.PayoutStatusProcessing:
		return uc.payPayout(ctx, details)
	default:
		return fmt.Errorf("process payout %s: status %q is not processable", activityID, details.Payout.Status)
	}
}

func (uc ProcessPayout) preparePayout(ctx context.Context, details PayoutDetails) error {
	payout := details.Payout
	result, providerErr := uc.provider.PreparePayout(ctx, payout.ActivityID, payout.AmountKopecks)
	if providerErr != nil {
		scheduleErr := uc.payouts.SchedulePayoutPreparationRetry(ctx, payout.ActivityID, defaultPayoutRetryDelay)
		return joinPayoutErrors(fmt.Errorf("prepare payout with provider: %w", providerErr), scheduleErr)
	}

	switch result.Status {
	case PreparePayoutStatusSuccess:
		if result.RequestID == "" {
			return uc.scheduleMalformedPreparation(ctx, payout.ActivityID, "empty request ID")
		}
		if result.ContractAmountKopecks < payout.AmountKopecks {
			return uc.scheduleMalformedPreparation(ctx, payout.ActivityID, "contract amount is less than payout amount")
		}

		return uc.payouts.MarkPayoutPrepared(ctx, payout.ActivityID, result.RequestID, result.ContractAmountKopecks)

	case PreparePayoutStatusRefused:
		if result.Retryable {
			return uc.payouts.SchedulePayoutPreparationRetry(ctx, payout.ActivityID, defaultPayoutRetryDelay)
		}
		if result.FailureReason == "" || result.ProviderErrorCode == "" {
			return uc.scheduleMalformedPreparation(ctx, payout.ActivityID, "terminal refusal has no failure details")
		}

		return uc.payouts.MarkPayoutNotPaid(ctx, payout.ActivityID, result.FailureReason, result.ProviderErrorCode)

	default:
		return uc.scheduleMalformedPreparation(ctx, payout.ActivityID, fmt.Sprintf("unknown status %q", result.Status))
	}
}

func (uc ProcessPayout) payPayout(ctx context.Context, details PayoutDetails) error {
	payout := details.Payout
	if details.RequestID == nil || *details.RequestID == "" {
		return fmt.Errorf("process payout %s: status %q requires request ID", payout.ActivityID, payout.Status)
	}

	result, providerErr := uc.provider.PayPayout(ctx, *details.RequestID)
	if providerErr != nil {
		scheduleErr := uc.payouts.SchedulePayoutPaymentRetry(ctx, payout.ActivityID, defaultPayoutRetryDelay)
		return joinPayoutErrors(fmt.Errorf("pay payout with provider: %w", providerErr), scheduleErr)
	}

	switch result.Status {
	case PayPayoutStatusSuccess:
		if result.PaymentID == "" {
			return uc.scheduleMalformedPayment(ctx, payout.ActivityID, result.RetryAfter, "empty payment ID")
		}
		if result.CreditedAmountKopecks != payout.AmountKopecks {
			return uc.scheduleMalformedPayment(ctx, payout.ActivityID, result.RetryAfter, "credited amount differs from payout amount")
		}

		return uc.payouts.MarkPayoutSucceeded(ctx, payout.ActivityID, result.PaymentID, result.CreditedAmountKopecks)

	case PayPayoutStatusRefused:
		if result.FailureReason == "" || result.ProviderErrorCode == "" {
			return uc.scheduleMalformedPayment(ctx, payout.ActivityID, result.RetryAfter, "refusal has no failure details")
		}

		return uc.payouts.MarkPayoutNotPaid(ctx, payout.ActivityID, result.FailureReason, result.ProviderErrorCode)

	case PayPayoutStatusInProgress, PayPayoutStatusUnknown:
		return uc.payouts.SchedulePayoutPaymentRetry(ctx, payout.ActivityID, normalizedPayoutRetryDelay(result.RetryAfter))

	default:
		return uc.scheduleMalformedPayment(ctx, payout.ActivityID, result.RetryAfter, fmt.Sprintf("unknown status %q", result.Status))
	}
}

func (uc ProcessPayout) scheduleMalformedPreparation(ctx context.Context, activityID uuid.UUID, reason string) error {
	responseErr := fmt.Errorf("prepare payout with provider: invalid response: %s", reason)
	scheduleErr := uc.payouts.SchedulePayoutPreparationRetry(ctx, activityID, defaultPayoutRetryDelay)
	return joinPayoutErrors(responseErr, scheduleErr)
}

func (uc ProcessPayout) scheduleMalformedPayment(ctx context.Context, activityID uuid.UUID, retryAfter time.Duration, reason string) error {
	responseErr := fmt.Errorf("pay payout with provider: invalid response: %s", reason)
	scheduleErr := uc.payouts.SchedulePayoutPaymentRetry(ctx, activityID, normalizedPayoutRetryDelay(retryAfter))
	return joinPayoutErrors(responseErr, scheduleErr)
}

func normalizedPayoutRetryDelay(retryAfter time.Duration) time.Duration {
	if retryAfter <= 0 {
		return defaultPayoutRetryDelay
	}
	return retryAfter
}

func joinPayoutErrors(primary error, secondary error) error {
	if secondary == nil {
		return errors.Join(ErrPayoutRetryScheduled, primary)
	}
	return errors.Join(primary, fmt.Errorf("schedule payout retry: %w", secondary))
}
