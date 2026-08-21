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
	ID                          uuid.UUID                `json:"id"`
	Status                      domain.ActivityStatus    `json:"status"`
	StartedAt                   time.Time                `json:"started_at"`
	FinishedAt                  time.Time                `json:"finished_at"`
	Steps                       int64                    `json:"steps"`
	ReceivedAt                  time.Time                `json:"received_at"`
	ServerActiveDurationSeconds *int64                   `json:"server_active_duration_seconds"`
	Decision                    *domain.ActivityDecision `json:"decision"`
	RewardAmountKopecks         *int64                   `json:"reward_amount_kopecks"`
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
		writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
		return
	}

	writeJSON(w, http.StatusOK, getActivityResponse{
		ID:                          details.Activity.ID,
		Status:                      details.Status,
		StartedAt:                   details.Activity.StartedAt,
		FinishedAt:                  details.Activity.FinishedAt,
		Steps:                       details.Activity.Steps,
		ReceivedAt:                  details.ReceivedAt,
		ServerActiveDurationSeconds: details.ServerActiveDurationSeconds,
		Decision:                    details.Decision,
		RewardAmountKopecks:         details.RewardAmountKopecks,
	})
}
