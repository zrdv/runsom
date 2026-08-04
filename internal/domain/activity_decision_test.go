package domain

import (
	"testing"
	"time"
)

func TestEvaluateActivity(t *testing.T) {
	startedAt := time.Date(2026, time.August, 4, 8, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		activity Activity
		want     ActivityDecision
	}{
		{
			name: "accepts exactly ninety active minutes",
			activity: Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(90 * time.Minute),
				Steps:      1,
			},
			want: ActivityAccepted,
		},
		{
			name: "rejects one second below minimum duration",
			activity: Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(90*time.Minute - time.Second),
				Steps:      1,
			},
			want: ActivityRejectedShort,
		},
		{
			name: "rejects activity without steps",
			activity: Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(100 * time.Minute),
				Steps:      0,
			},
			want: ActivityRejectedWithoutSteps,
		},
		{
			name: "rejects activity with negative steps",
			activity: Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(100 * time.Minute),
				Steps:      -1,
			},
			want: ActivityRejectedWithoutSteps,
		},
		{
			name: "subtracts pause from total duration",
			activity: Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(100 * time.Minute),
				Steps:      1,
				Pauses: []Pause{
					{
						StartedAt:  startedAt.Add(80 * time.Minute),
						FinishedAt: startedAt.Add(90*time.Minute + time.Second),
					},
				},
			},
			want: ActivityRejectedShort,
		},
		{
			name: "sums multiple pauses and accepts exactly ninety active minutes",
			activity: Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(120 * time.Minute),
				Steps:      1,
				Pauses: []Pause{
					{
						StartedAt:  startedAt.Add(20 * time.Minute),
						FinishedAt: startedAt.Add(30 * time.Minute),
					},
					{
						StartedAt:  startedAt.Add(60 * time.Minute),
						FinishedAt: startedAt.Add(80 * time.Minute),
					},
				},
			},
			want: ActivityAccepted,
		},
		{
			name: "prioritizes insufficient duration when both rules fail",
			activity: Activity{
				StartedAt:  startedAt,
				FinishedAt: startedAt.Add(30 * time.Minute),
				Steps:      0,
			},
			want: ActivityRejectedShort,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EvaluateActivity(tt.activity); got != tt.want {
				t.Errorf("EvaluateActivity() = %q, want %q", got, tt.want)
			}
		})
	}
}
