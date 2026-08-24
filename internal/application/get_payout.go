package application

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/domain"
)

// PayoutDetails описывает полное сохранённое состояние выплаты,
// необходимое для её обработки и продолжения после перезапуска сервиса.
type PayoutDetails struct {
	// Payout содержит идентификатор активности, назначенную сумму
	// и текущее состояние выплаты.
	Payout domain.Payout

	// ContractAmountKopecks содержит рассчитанную провайдером сумму,
	// которая должна быть списана с кошелька с учётом комиссии.
	// Значение отсутствует, пока провайдер не сообщил его.
	ContractAmountKopecks *int64

	// CreditedAmountKopecks содержит сумму, фактически зачисленную
	// получателю. Значение появляется после успешной выплаты.
	CreditedAmountKopecks *int64

	// RequestID содержит идентификатор подготовленного запроса,
	// выданный платёжным провайдером. Он используется для выполнения
	// и безопасного повторения обработки одной и той же выплаты.
	RequestID *string

	// PaymentID содержит идентификатор завершённой операции,
	// выданный платёжным провайдером после успешной выплаты.
	PaymentID *string

	// FailureReason содержит нормализованную внутреннюю причину,
	// по которой Runsom окончательно отказался от выплаты.
	FailureReason *domain.PayoutFailureReason

	// ProviderErrorCode содержит исходный код ошибки платёжного
	// провайдера и сохраняется для диагностики.
	ProviderErrorCode *string

	// ProcessAttempts содержит количество зафиксированных попыток
	// обращения процессора выплаты к платёжному провайдеру.
	ProcessAttempts int

	// NextAttemptAt задаёт момент, не раньше которого выплату
	// разрешено снова взять в обработку.
	NextAttemptAt time.Time

	// CreatedAt содержит время создания выплаты.
	CreatedAt time.Time

	// UpdatedAt содержит время последнего изменения выплаты.
	UpdatedAt time.Time
}

type PayoutReader interface {
	GetPayout(context.Context, uuid.UUID) (PayoutDetails, error)
}
