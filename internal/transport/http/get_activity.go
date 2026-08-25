package httptransport

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

type getActivityResponse struct {
	ID                          uuid.UUID                   `json:"id"`
	Status                      domain.ActivityStatus       `json:"status"`
	Outcome                     application.ActivityOutcome `json:"outcome"`
	Simulated                   bool                        `json:"simulated"`
	StartedAt                   time.Time                   `json:"started_at"`
	FinishedAt                  time.Time                   `json:"finished_at"`
	Steps                       int64                       `json:"steps"`
	ReceivedAt                  time.Time                   `json:"received_at"`
	ServerActiveDurationSeconds *int64                      `json:"server_active_duration_seconds"`
	Decision                    *domain.ActivityDecision    `json:"decision"`
	RewardAmountKopecks         *int64                      `json:"reward_amount_kopecks"`
	Payout                      *activityPayoutResponse     `json:"payout"`
}

type activityPayoutResponse struct {
	Status                domain.PayoutStatus         `json:"status"`
	AmountKopecks         int64                       `json:"amount_kopecks"`
	CreditedAmountKopecks *int64                      `json:"credited_amount_kopecks"`
	FailureReason         *domain.PayoutFailureReason `json:"failure_reason"`
}

func (h *Handler) GetActivity(w http.ResponseWriter, r *http.Request) {
	activityID, err := uuid.Parse(r.PathValue("activity_id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Activity ID is invalid")
		return
	}

	details, err := h.getActivity.Execute(r.Context(), activityID)
	if errors.Is(err, application.ErrActivityNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Activity not found")
		return
	}
	if err != nil {
		h.logger.ErrorContext(r.Context(), "get activity failed", "activity_id", activityID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
		return
	}

	response := getActivityResponse{
		ID:                          details.Activity.ID,
		Status:                      details.Status,
		Outcome:                     details.Outcome,
		Simulated:                   details.Simulated,
		StartedAt:                   details.Activity.StartedAt,
		FinishedAt:                  details.Activity.FinishedAt,
		Steps:                       details.Activity.Steps,
		ReceivedAt:                  details.ReceivedAt,
		ServerActiveDurationSeconds: details.ServerActiveDurationSeconds,
		Decision:                    details.Decision,
		RewardAmountKopecks:         details.RewardAmountKopecks,
	}
	if details.Payout != nil {
		response.Payout = &activityPayoutResponse{
			Status:                details.Payout.Status,
			AmountKopecks:         details.Payout.AmountKopecks,
			CreditedAmountKopecks: details.Payout.CreditedAmountKopecks,
			FailureReason:         details.Payout.FailureReason,
		}
	}

	writeJSON(w, http.StatusOK, response)
}
