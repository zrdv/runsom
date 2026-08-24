package httptransport

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
	"github.com/zrdv/runsom/internal/transport/http/dto"
)

type createActivityResponse struct {
	ActivityID uuid.UUID             `json:"activity_id"`
	Status     domain.ActivityStatus `json:"status"`
	ReceivedAt time.Time             `json:"received_at"`
}

func (h *Handler) CreateActivity(w http.ResponseWriter, r *http.Request) {
	var request dto.CreateActivityRequest

	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "Request body is invalid")
		return
	}

	if err := request.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	if !request.HasSupportedSchemaVersion() {
		writeError(w, http.StatusUnprocessableEntity, "unsupported_schema_version", "Activity schema version is not supported")
		return
	}

	activity := request.ToDomain()

	receipt, err := h.submitActivity.Execute(r.Context(), activity)
	if errors.Is(err, application.ErrActivityAlreadyExists) {
		writeError(w, http.StatusConflict, "duplicate_activity", "Activity already exists")
		return
	}
	if err != nil {
		h.logger.ErrorContext(r.Context(), "submit activity failed", "activity_id", activity.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
		return
	}
	h.logger.InfoContext(r.Context(), "activity submitted", "activity_id", receipt.ID, "activity_status", receipt.Status)

	writeJSON(w, http.StatusAccepted, createActivityResponse{
		ActivityID: receipt.ID,
		Status:     receipt.Status,
		ReceivedAt: receipt.ReceivedAt,
	})
}
