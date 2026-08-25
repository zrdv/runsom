package application

import "errors"

var (
	ErrActivityAlreadyExists = errors.New("activity already exists")
	ErrActivityNotFound      = errors.New("activity not found")
	ErrNoActivitiesToProcess = errors.New("no activities to process")

	ErrNoPayoutsToProcess   = errors.New("no payouts to process")
	ErrPayoutNotFound       = errors.New("payout not found")
	ErrPayoutRetryScheduled = errors.New("payout retry scheduled")
	ErrPayoutStateConflict  = errors.New("payout state conflict")
	ErrInvalidPagination    = errors.New("invalid pagination")
)
