package httptransport

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
)

const (
	defaultActivityHistoryPage     = 1
	defaultActivityHistoryPageSize = 20
)

type listActivitiesResponse struct {
	Activities []activityHistoryItemResponse `json:"activities"`
	Pagination activityHistoryPagination     `json:"pagination"`
}

type activityHistoryItemResponse struct {
	ID                    uuid.UUID                   `json:"id"`
	Outcome               application.ActivityOutcome `json:"outcome"`
	Simulated             bool                        `json:"simulated"`
	FinishedAt            time.Time                   `json:"finished_at"`
	ActiveDurationSeconds int64                       `json:"active_duration_seconds"`
	PaidAmountKopecks     *int64                      `json:"paid_amount_kopecks"`
}

type activityHistoryPagination struct {
	Page     int  `json:"page"`
	PageSize int  `json:"page_size"`
	HasNext  bool `json:"has_next"`
}

func (h *Handler) ListActivities(w http.ResponseWriter, r *http.Request) {
	page, err := positiveQueryParameter(r, "page", defaultActivityHistoryPage)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "page must be a positive integer")
		return
	}
	pageSize, err := positiveQueryParameter(r, "page_size", defaultActivityHistoryPageSize)
	if err != nil || pageSize > application.MaxActivityHistoryPageSize {
		writeError(w, http.StatusBadRequest, "invalid_request", "page_size must be between 1 and 100")
		return
	}

	if h.listActivities == nil {
		h.logger.ErrorContext(r.Context(), "list activities failed", "error", "activity lister is not configured")
		writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
		return
	}

	result, err := h.listActivities.Execute(r.Context(), page, pageSize)
	if errors.Is(err, application.ErrInvalidPagination) {
		writeError(w, http.StatusBadRequest, "invalid_request", "Pagination parameters are invalid")
		return
	}
	if err != nil {
		h.logger.ErrorContext(r.Context(), "list activities failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Internal server error")
		return
	}

	activities := make([]activityHistoryItemResponse, 0, len(result.Activities))
	for _, item := range result.Activities {
		activities = append(activities, activityHistoryItemResponse{
			ID:                    item.ID,
			Outcome:               item.Outcome,
			Simulated:             item.Simulated,
			FinishedAt:            item.FinishedAt,
			ActiveDurationSeconds: item.ActiveDurationSeconds,
			PaidAmountKopecks:     item.PaidAmountKopecks,
		})
	}

	writeJSON(w, http.StatusOK, listActivitiesResponse{
		Activities: activities,
		Pagination: activityHistoryPagination{
			Page:     result.Page,
			PageSize: result.PageSize,
			HasNext:  result.HasNext,
		},
	})
}

func positiveQueryParameter(r *http.Request, name string, defaultValue int) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return defaultValue, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 0, application.ErrInvalidPagination
	}
	return value, nil
}
