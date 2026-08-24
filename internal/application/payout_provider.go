package application

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

// PayoutProvider выполняет отдельные операции внешнего платёжного сервиса.
// Он не управляет повторами и не сохраняет состояние выплаты.
type PayoutProvider interface {
	PreparePayout(context.Context, uuid.UUID, int64) (PreparePayoutResult, error)
	PayPayout(context.Context, string) (PayPayoutResult, error)
}

// PreparePayoutStatus описывает результат подготовки выплаты провайдером.
type PreparePayoutStatus string

const (
	// PreparePayoutStatusSuccess означает, что выплата подготовлена и получен request_id.
	PreparePayoutStatusSuccess PreparePayoutStatus = "success"

	// PreparePayoutStatusRefused означает, что провайдер отказал в подготовке выплаты.
	PreparePayoutStatusRefused PreparePayoutStatus = "refused"
)

// PreparePayoutResult содержит нормализованный ответ операции подготовки выплаты.
type PreparePayoutResult struct {
	// Status сообщает, подготовлена выплата или провайдер отказал.
	Status PreparePayoutStatus

	// RequestID идентифицирует подготовленную выплату у провайдера.
	// Для успешного результата значение обязательно.
	RequestID string

	// ContractAmountKopecks содержит сумму списания вместе с комиссией.
	// Для успешного результата она должна покрывать сумму выплаты.
	ContractAmountKopecks int64

	// FailureReason содержит нормализованную причину окончательного отказа.
	FailureReason domain.PayoutFailureReason

	// ProviderErrorCode содержит исходный код отказа провайдера.
	ProviderErrorCode string

	// Retryable указывает, что отказ подготовки является временным.
	Retryable bool
}

// PayPayoutStatus описывает результат выполнения ранее подготовленной выплаты.
type PayPayoutStatus string

const (
	// PayPayoutStatusSuccess означает, что деньги зачислены получателю.
	PayPayoutStatusSuccess PayPayoutStatus = "success"

	// PayPayoutStatusRefused означает окончательный отказ провайдера.
	PayPayoutStatusRefused PayPayoutStatus = "refused"

	// PayPayoutStatusInProgress означает, что окончательный результат ещё неизвестен.
	PayPayoutStatusInProgress PayPayoutStatus = "in_progress"

	// PayPayoutStatusUnknown означает непонятный ответ, который нельзя считать ни успехом, ни отказом.
	PayPayoutStatusUnknown PayPayoutStatus = "unknown"
)

// PayPayoutResult содержит нормализованный ответ операции выполнения выплаты.
type PayPayoutResult struct {
	// Status сообщает окончательный или промежуточный результат выплаты.
	Status PayPayoutStatus

	// PaymentID идентифицирует успешно проведённый платёж у провайдера.
	PaymentID string

	// CreditedAmountKopecks содержит фактически зачисленную получателю сумму.
	CreditedAmountKopecks int64

	// FailureReason содержит нормализованную причину окончательного отказа.
	FailureReason domain.PayoutFailureReason

	// ProviderErrorCode содержит исходный код отказа провайдера.
	ProviderErrorCode string

	// RetryAfter задаёт рекомендованную задержку перед повторной проверкой.
	RetryAfter time.Duration
}
