package domain

import "github.com/google/uuid"

type PayoutStatus string

const (
	PayoutStatusPending    PayoutStatus = "pending"
	PayoutStatusPrepared   PayoutStatus = "prepared"
	PayoutStatusProcessing PayoutStatus = "processing"
	PayoutStatusSucceeded  PayoutStatus = "succeeded"
	PayoutStatusNotPaid    PayoutStatus = "not_paid"
)

type Payout struct {
	ActivityID    uuid.UUID
	Status        PayoutStatus
	AmountKopecks int64
}
