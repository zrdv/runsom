package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
	logger   *slog.Logger
}

func NewProcessPayout(payouts ProcessPayoutStore, provider PayoutProvider, logger *slog.Logger) ProcessPayout {
	return ProcessPayout{
		payouts:  payouts,
		provider: provider,
		logger:   loggerOrDiscard(logger),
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
		if scheduleErr == nil {
			uc.logPayoutRetry(ctx, payout.ActivityID, "prepare", defaultPayoutRetryDelay, providerErr)
		}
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

		if err := uc.payouts.MarkPayoutPrepared(ctx, payout.ActivityID, result.RequestID, result.ContractAmountKopecks); err != nil {
			return err
		}
		uc.logger.InfoContext(ctx, "payout prepared",
			"activity_id", payout.ActivityID,
			"payout_status", domain.PayoutStatusPrepared,
			"amount_kopecks", payout.AmountKopecks,
			"contract_amount_kopecks", result.ContractAmountKopecks,
		)
		return nil

	case PreparePayoutStatusRefused:
		if result.Retryable {
			if err := uc.payouts.SchedulePayoutPreparationRetry(ctx, payout.ActivityID, defaultPayoutRetryDelay); err != nil {
				return err
			}
			uc.logPayoutRetry(ctx, payout.ActivityID, "prepare", defaultPayoutRetryDelay, nil,
				"provider_error_code", result.ProviderErrorCode,
			)
			return nil
		}
		if result.FailureReason == "" || result.ProviderErrorCode == "" {
			return uc.scheduleMalformedPreparation(ctx, payout.ActivityID, "terminal refusal has no failure details")
		}

		return uc.markPayoutNotPaid(ctx, payout.ActivityID, result.FailureReason, result.ProviderErrorCode)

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
		if scheduleErr == nil {
			uc.logPayoutRetry(ctx, payout.ActivityID, "pay", defaultPayoutRetryDelay, providerErr)
		}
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

		if err := uc.payouts.MarkPayoutSucceeded(ctx, payout.ActivityID, result.PaymentID, result.CreditedAmountKopecks); err != nil {
			return err
		}
		uc.logger.InfoContext(ctx, "payout succeeded",
			"activity_id", payout.ActivityID,
			"payout_status", domain.PayoutStatusSucceeded,
			"amount_kopecks", payout.AmountKopecks,
			"credited_amount_kopecks", result.CreditedAmountKopecks,
		)
		return nil

	case PayPayoutStatusRefused:
		if result.FailureReason == "" || result.ProviderErrorCode == "" {
			return uc.scheduleMalformedPayment(ctx, payout.ActivityID, result.RetryAfter, "refusal has no failure details")
		}

		return uc.markPayoutNotPaid(ctx, payout.ActivityID, result.FailureReason, result.ProviderErrorCode)

	case PayPayoutStatusInProgress, PayPayoutStatusUnknown:
		retryAfter := normalizedPayoutRetryDelay(result.RetryAfter)
		if err := uc.payouts.SchedulePayoutPaymentRetry(ctx, payout.ActivityID, retryAfter); err != nil {
			return err
		}
		uc.logPayoutRetry(ctx, payout.ActivityID, "pay", retryAfter, nil)
		return nil

	default:
		return uc.scheduleMalformedPayment(ctx, payout.ActivityID, result.RetryAfter, fmt.Sprintf("unknown status %q", result.Status))
	}
}

func (uc ProcessPayout) scheduleMalformedPreparation(ctx context.Context, activityID uuid.UUID, reason string) error {
	responseErr := fmt.Errorf("prepare payout with provider: invalid response: %s", reason)
	scheduleErr := uc.payouts.SchedulePayoutPreparationRetry(ctx, activityID, defaultPayoutRetryDelay)
	if scheduleErr == nil {
		uc.logPayoutRetry(ctx, activityID, "prepare", defaultPayoutRetryDelay, responseErr)
	}
	return joinPayoutErrors(responseErr, scheduleErr)
}

func (uc ProcessPayout) scheduleMalformedPayment(ctx context.Context, activityID uuid.UUID, retryAfter time.Duration, reason string) error {
	responseErr := fmt.Errorf("pay payout with provider: invalid response: %s", reason)
	normalizedRetryAfter := normalizedPayoutRetryDelay(retryAfter)
	scheduleErr := uc.payouts.SchedulePayoutPaymentRetry(ctx, activityID, normalizedRetryAfter)
	if scheduleErr == nil {
		uc.logPayoutRetry(ctx, activityID, "pay", normalizedRetryAfter, responseErr)
	}
	return joinPayoutErrors(responseErr, scheduleErr)
}

func (uc ProcessPayout) markPayoutNotPaid(ctx context.Context, activityID uuid.UUID, failureReason domain.PayoutFailureReason, providerErrorCode string) error {
	if err := uc.payouts.MarkPayoutNotPaid(ctx, activityID, failureReason, providerErrorCode); err != nil {
		return err
	}
	uc.logger.WarnContext(ctx, "payout not paid",
		"activity_id", activityID,
		"payout_status", domain.PayoutStatusNotPaid,
		"failure_reason", failureReason,
		"provider_error_code", providerErrorCode,
	)
	return nil
}

func (uc ProcessPayout) logPayoutRetry(ctx context.Context, activityID uuid.UUID, step string, retryAfter time.Duration, processErr error, extraAttributes ...any) {
	payoutStatus := domain.PayoutStatusProcessing
	if step == "prepare" {
		payoutStatus = domain.PayoutStatusPending
	}
	attributes := []any{
		"activity_id", activityID,
		"payout_status", payoutStatus,
		"step", step,
		"retry_after_ms", retryAfter.Milliseconds(),
	}
	if processErr != nil {
		attributes = append(attributes, "error", processErr)
	}
	attributes = append(attributes, extraAttributes...)
	uc.logger.WarnContext(ctx, "payout retry scheduled", attributes...)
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
