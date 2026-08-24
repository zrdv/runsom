package domain

// PayoutFailureReason описывает нормализованную окончательную причину невыплаты.
// Она не зависит от названий ошибок конкретного платёжного провайдера.
type PayoutFailureReason string

const (
	// PayoutFailureInsufficientFunds означает, что на кошельке не хватило денег.
	// Runsom не создаёт долг и не повторяет такую выплату после пополнения кошелька.
	PayoutFailureInsufficientFunds PayoutFailureReason = "insufficient_funds"

	// PayoutFailureProviderRefused означает окончательный отказ провайдера по иной причине.
	PayoutFailureProviderRefused PayoutFailureReason = "provider_refused"
)
