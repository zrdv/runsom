package domain

import "time"

type ActivityDecision string

const (
	ActivityAccepted             ActivityDecision = "accepted"
	ActivityRejectedShort        ActivityDecision = "insufficient_duration"
	ActivityRejectedWithoutSteps ActivityDecision = "no_steps"
)

func EvaluateActivity(a Activity) ActivityDecision {
	if a.ActiveDuration() < 90*time.Minute {
		return ActivityRejectedShort
	}

	if a.Steps <= 0 {
		return ActivityRejectedWithoutSteps
	}

	return ActivityAccepted
}
