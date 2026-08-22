package domain

type ActivityStatus string

const (
	ActivityStatusProcessing ActivityStatus = "processing"
	ActivityStatusRejected   ActivityStatus = "rejected"
	ActivityStatusSimulated  ActivityStatus = "simulated"
	ActivityStatusAccepted   ActivityStatus = "accepted"
)
