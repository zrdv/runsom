package domain

import "github.com/google/uuid"

// PayoutStatus указывает, на каком шаге жизненного цикла находится выплата.
type PayoutStatus string

const (
	// PayoutStatusPending означает, что выплата создана, но ещё не подготовлена провайдером.
	PayoutStatusPending PayoutStatus = "pending"

	// PayoutStatusPrepared означает, что провайдер вернул request_id, но перевод ещё не завершён.
	PayoutStatusPrepared PayoutStatus = "prepared"

	// PayoutStatusProcessing означает, что результат перевода неизвестен и его нужно проверить повторно.
	PayoutStatusProcessing PayoutStatus = "processing"

	// PayoutStatusSucceeded означает, что деньги успешно зачислены получателю.
	PayoutStatusSucceeded PayoutStatus = "succeeded"

	// PayoutStatusNotPaid означает окончательный отказ от выплаты без образования долга.
	PayoutStatusNotPaid PayoutStatus = "not_paid"
)

type Payout struct {
	ActivityID    uuid.UUID
	Status        PayoutStatus
	AmountKopecks int64
}
