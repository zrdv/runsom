package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

type fakeActivitySubmitter struct {
	execute func(context.Context, domain.Activity) (application.ActivityReceipt, error)
}

func (f fakeActivitySubmitter) Execute(ctx context.Context, activity domain.Activity) (application.ActivityReceipt, error) {
	return f.execute(ctx, activity)
}

type fakeActivityGetter struct {
	execute func(context.Context, uuid.UUID) (application.ActivityDetails, error)
}

func (f fakeActivityGetter) Execute(ctx context.Context, activityID uuid.UUID) (application.ActivityDetails, error) {
	return f.execute(ctx, activityID)
}

type fakeActivityLister struct {
	execute func(context.Context, int, int) (application.ActivityHistoryPage, error)
}

func (f fakeActivityLister) Execute(ctx context.Context, page int, pageSize int) (application.ActivityHistoryPage, error) {
	return f.execute(ctx, page, pageSize)
}

func TestHandlerCreateActivity(t *testing.T) {
	activityID := uuid.New()
	receivedAt := time.Date(2026, time.August, 21, 10, 0, 0, 0, time.UTC)
	var submittedActivity domain.Activity

	submitter := fakeActivitySubmitter{
		execute: func(_ context.Context, activity domain.Activity) (application.ActivityReceipt, error) {
			submittedActivity = activity
			return application.ActivityReceipt{
				ID:         activity.ID,
				Status:     domain.ActivityStatusProcessing,
				ReceivedAt: receivedAt,
			}, nil
		},
	}

	handler := NewHandler(submitter, unexpectedActivityGetter(t), nil)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/activities", strings.NewReader(validCreateActivityJSON(activityID, 1)))
	response := httptest.NewRecorder()

	handler.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusAccepted, response.Body.String())
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("Content-Type = %q, want %q", contentType, "application/json")
	}

	var got createActivityResponse
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if got.ActivityID != activityID {
		t.Errorf("activity_id = %s, want %s", got.ActivityID, activityID)
	}
	if got.Status != domain.ActivityStatusProcessing {
		t.Errorf("status = %q, want %q", got.Status, domain.ActivityStatusProcessing)
	}
	if !got.ReceivedAt.Equal(receivedAt) {
		t.Errorf("received_at = %v, want %v", got.ReceivedAt, receivedAt)
	}

	if submittedActivity.ID != activityID {
		t.Errorf("submitted activity ID = %s, want %s", submittedActivity.ID, activityID)
	}
	if submittedActivity.Steps != 8420 {
		t.Errorf("submitted activity steps = %d, want %d", submittedActivity.Steps, 8420)
	}
	if submittedActivity.DeviceTimeZone != "Europe/Moscow" {
		t.Errorf("submitted device timezone = %q, want %q", submittedActivity.DeviceTimeZone, "Europe/Moscow")
	}
	if submittedActivity.SchemaVersion != 1 {
		t.Errorf("submitted schema version = %d, want %d", submittedActivity.SchemaVersion, 1)
	}
	if len(submittedActivity.Pauses) != 0 {
		t.Errorf("submitted pauses count = %d, want 0", len(submittedActivity.Pauses))
	}
}

func TestHandlerCreateActivityErrors(t *testing.T) {
	activityID := uuid.New()

	tests := []struct {
		name       string
		method     string
		body       string
		submitErr  error
		wantStatus int
		wantCode   string
		wantSubmit bool
	}{
		{
			name:       "invalid JSON",
			method:     http.MethodPost,
			body:       `{`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_request",
		},
		{
			name:   "missing required field",
			method: http.MethodPost,
			body: `{
				"id": "019abcde-0000-7000-8000-000000000001",
				"started_at": "2026-08-21T08:00:00Z",
				"finished_at": "2026-08-21T09:40:00Z",
				"pauses": [],
				"device_timezone": "Europe/Moscow",
				"schema_version": 1
			}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_request",
		},
		{
			name:       "unsupported schema version",
			method:     http.MethodPost,
			body:       validCreateActivityJSON(activityID, 2),
			wantStatus: http.StatusUnprocessableEntity,
			wantCode:   "unsupported_schema_version",
		},
		{
			name:       "application error",
			method:     http.MethodPost,
			body:       validCreateActivityJSON(activityID, 1),
			submitErr:  errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
			wantSubmit: true,
		},
		{
			name:       "wrong HTTP method",
			method:     http.MethodDelete,
			body:       "",
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "duplicate activity",
			method:     http.MethodPost,
			body:       validCreateActivityJSON(activityID, 1),
			submitErr:  application.ErrActivityAlreadyExists,
			wantStatus: http.StatusConflict,
			wantCode:   "duplicate_activity",
			wantSubmit: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			submitCalled := false
			submitter := fakeActivitySubmitter{
				execute: func(_ context.Context, activity domain.Activity) (application.ActivityReceipt, error) {
					submitCalled = true
					return application.ActivityReceipt{
						ID:         activity.ID,
						Status:     domain.ActivityStatusProcessing,
						ReceivedAt: time.Now(),
					}, tt.submitErr
				},
			}

			handler := NewHandler(submitter, unexpectedActivityGetter(t), nil)
			request := httptest.NewRequest(tt.method, "/api/v1/activities", strings.NewReader(tt.body))
			response := httptest.NewRecorder()

			handler.Routes().ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, tt.wantStatus, response.Body.String())
			}
			if submitCalled != tt.wantSubmit {
				t.Errorf("submit called = %t, want %t", submitCalled, tt.wantSubmit)
			}

			if tt.wantCode == "" {
				return
			}

			var got errorResponse
			if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if got.Error.Code != tt.wantCode {
				t.Errorf("error code = %q, want %q", got.Error.Code, tt.wantCode)
			}
		})
	}
}

func TestHandlerGetActivity(t *testing.T) {
	activityID := uuid.New()
	startedAt := time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(100 * time.Minute)
	receivedAt := time.Date(2026, time.August, 21, 10, 0, 0, 0, time.UTC)
	serverDuration := int64(6000)
	decision := domain.ActivityAccepted
	rewardAmount := int64(150000)
	var requestedActivityID uuid.UUID

	getter := fakeActivityGetter{
		execute: func(_ context.Context, gotActivityID uuid.UUID) (application.ActivityDetails, error) {
			requestedActivityID = gotActivityID
			return application.ActivityDetails{
				Activity: domain.Activity{
					ID:         activityID,
					StartedAt:  startedAt,
					FinishedAt: finishedAt,
					Steps:      8420,
				},
				Status:                      domain.ActivityStatusSimulated,
				Outcome:                     application.ActivityOutcomePaid,
				Simulated:                   true,
				ServerActiveDurationSeconds: &serverDuration,
				Decision:                    &decision,
				RewardAmountKopecks:         &rewardAmount,
				ReceivedAt:                  receivedAt,
			}, nil
		},
	}

	handler := NewHandler(unexpectedActivitySubmitter(t), getter, nil)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/activities/"+activityID.String(), nil)
	response := httptest.NewRecorder()

	handler.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("Content-Type = %q, want %q", contentType, "application/json")
	}
	if requestedActivityID != activityID {
		t.Errorf("requested activity ID = %s, want %s", requestedActivityID, activityID)
	}

	var got getActivityResponse
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if got.ID != activityID {
		t.Errorf("id = %s, want %s", got.ID, activityID)
	}
	if got.Status != domain.ActivityStatusSimulated {
		t.Errorf("status = %q, want %q", got.Status, domain.ActivityStatusSimulated)
	}
	if got.Outcome != application.ActivityOutcomePaid || !got.Simulated {
		t.Errorf("outcome = %q simulated=%t, want paid simulation", got.Outcome, got.Simulated)
	}
	if !got.StartedAt.Equal(startedAt) {
		t.Errorf("started_at = %v, want %v", got.StartedAt, startedAt)
	}
	if !got.FinishedAt.Equal(finishedAt) {
		t.Errorf("finished_at = %v, want %v", got.FinishedAt, finishedAt)
	}
	if got.Steps != 8420 {
		t.Errorf("steps = %d, want %d", got.Steps, 8420)
	}
	if !got.ReceivedAt.Equal(receivedAt) {
		t.Errorf("received_at = %v, want %v", got.ReceivedAt, receivedAt)
	}
	if got.ServerActiveDurationSeconds == nil || *got.ServerActiveDurationSeconds != serverDuration {
		t.Errorf("server_active_duration_seconds = %v, want %d", got.ServerActiveDurationSeconds, serverDuration)
	}
	if got.Decision == nil || *got.Decision != decision {
		t.Errorf("decision = %v, want %q", got.Decision, decision)
	}
	if got.RewardAmountKopecks == nil || *got.RewardAmountKopecks != rewardAmount {
		t.Errorf("reward_amount_kopecks = %v, want %d", got.RewardAmountKopecks, rewardAmount)
	}
	if got.Payout != nil {
		t.Errorf("payout = %+v, want nil", got.Payout)
	}
}

func TestHandlerGetActivityIncludesPayout(t *testing.T) {
	activityID := uuid.New()
	startedAt := time.Date(2026, time.August, 24, 10, 0, 0, 0, time.UTC)
	serverDuration := int64(6000)
	decision := domain.ActivityAccepted
	creditedAmount := int64(10000)

	getter := fakeActivityGetter{
		execute: func(context.Context, uuid.UUID) (application.ActivityDetails, error) {
			return application.ActivityDetails{
				Activity: domain.Activity{
					ID:         activityID,
					StartedAt:  startedAt,
					FinishedAt: startedAt.Add(100 * time.Minute),
					Steps:      7000,
				},
				Status:                      domain.ActivityStatusAccepted,
				Outcome:                     application.ActivityOutcomePaid,
				ServerActiveDurationSeconds: &serverDuration,
				Decision:                    &decision,
				Payout: &application.ActivityPayoutDetails{
					Status:                domain.PayoutStatusSucceeded,
					AmountKopecks:         10000,
					CreditedAmountKopecks: &creditedAmount,
				},
			}, nil
		},
	}

	handler := NewHandler(unexpectedActivitySubmitter(t), getter, nil)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/activities/"+activityID.String(), nil)
	response := httptest.NewRecorder()

	handler.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}

	var got getActivityResponse
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Status != domain.ActivityStatusAccepted {
		t.Errorf("activity status = %q, want accepted", got.Status)
	}
	if got.Payout == nil {
		t.Fatal("payout = nil, want succeeded payout")
	}
	if got.Payout.Status != domain.PayoutStatusSucceeded {
		t.Errorf("payout status = %q, want succeeded", got.Payout.Status)
	}
	if got.Payout.AmountKopecks != 10000 {
		t.Errorf("payout amount = %d, want 10000", got.Payout.AmountKopecks)
	}
	if got.Payout.CreditedAmountKopecks == nil || *got.Payout.CreditedAmountKopecks != 10000 {
		t.Errorf("credited amount = %v, want 10000", got.Payout.CreditedAmountKopecks)
	}
	if got.Payout.FailureReason != nil {
		t.Errorf("failure reason = %q, want nil", *got.Payout.FailureReason)
	}
}

func TestHandlerListActivities(t *testing.T) {
	activityID := uuid.New()
	finishedAt := time.Date(2026, time.August, 25, 12, 0, 0, 0, time.UTC)
	paidAmount := int64(150000)
	var gotPage int
	var gotPageSize int
	lister := fakeActivityLister{
		execute: func(_ context.Context, page int, pageSize int) (application.ActivityHistoryPage, error) {
			gotPage = page
			gotPageSize = pageSize
			return application.ActivityHistoryPage{
				Activities: []application.ActivityHistoryItem{
					{
						ID:                    activityID,
						Outcome:               application.ActivityOutcomePaid,
						FinishedAt:            finishedAt,
						ActiveDurationSeconds: 6000,
						PaidAmountKopecks:     &paidAmount,
					},
				},
				Page:     page,
				PageSize: pageSize,
				HasNext:  true,
			}, nil
		},
	}

	handler := NewHandler(unexpectedActivitySubmitter(t), unexpectedActivityGetter(t), nil, WithActivityLister(lister))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/activities", nil)
	response := httptest.NewRecorder()

	handler.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", response.Code, response.Body.String())
	}
	if gotPage != defaultActivityHistoryPage || gotPageSize != defaultActivityHistoryPageSize {
		t.Errorf("pagination = page %d size %d, want defaults", gotPage, gotPageSize)
	}

	var got listActivitiesResponse
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got.Activities) != 1 {
		t.Fatalf("activities count = %d, want 1", len(got.Activities))
	}
	item := got.Activities[0]
	if item.ID != activityID || item.Outcome != application.ActivityOutcomePaid {
		t.Errorf("activity item = %+v", item)
	}
	if item.PaidAmountKopecks == nil || *item.PaidAmountKopecks != paidAmount {
		t.Errorf("paid amount = %v, want %d", item.PaidAmountKopecks, paidAmount)
	}
	if !item.FinishedAt.Equal(finishedAt) || item.ActiveDurationSeconds != 6000 {
		t.Errorf("activity timing = %+v", item)
	}
	if got.Pagination.Page != 1 || got.Pagination.PageSize != 20 || !got.Pagination.HasNext {
		t.Errorf("pagination response = %+v", got.Pagination)
	}
}

func TestHandlerListActivitiesUsesRequestedPage(t *testing.T) {
	lister := fakeActivityLister{
		execute: func(_ context.Context, page int, pageSize int) (application.ActivityHistoryPage, error) {
			if page != 3 || pageSize != 50 {
				t.Errorf("pagination = page %d size %d, want page 3 size 50", page, pageSize)
			}
			return application.ActivityHistoryPage{Activities: []application.ActivityHistoryItem{}, Page: page, PageSize: pageSize}, nil
		},
	}
	handler := NewHandler(unexpectedActivitySubmitter(t), unexpectedActivityGetter(t), nil, WithActivityLister(lister))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/activities?page=3&page_size=50", nil)
	response := httptest.NewRecorder()

	handler.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", response.Code, response.Body.String())
	}
	var got listActivitiesResponse
	if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Activities == nil {
		t.Error("activities = null, want empty array")
	}
}

func TestHandlerListActivitiesErrors(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		listErr    error
		wantStatus int
		wantCode   string
		wantCall   bool
	}{
		{name: "page is not an integer", query: "?page=no", wantStatus: http.StatusBadRequest, wantCode: "invalid_request"},
		{name: "page is zero", query: "?page=0", wantStatus: http.StatusBadRequest, wantCode: "invalid_request"},
		{name: "page size is zero", query: "?page_size=0", wantStatus: http.StatusBadRequest, wantCode: "invalid_request"},
		{name: "page size exceeds maximum", query: "?page_size=101", wantStatus: http.StatusBadRequest, wantCode: "invalid_request"},
		{name: "application error", listErr: errors.New("database unavailable"), wantStatus: http.StatusInternalServerError, wantCode: "internal_error", wantCall: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			lister := fakeActivityLister{
				execute: func(context.Context, int, int) (application.ActivityHistoryPage, error) {
					called = true
					return application.ActivityHistoryPage{}, tt.listErr
				},
			}
			handler := NewHandler(unexpectedActivitySubmitter(t), unexpectedActivityGetter(t), nil, WithActivityLister(lister))
			request := httptest.NewRequest(http.MethodGet, "/api/v1/activities"+tt.query, nil)
			response := httptest.NewRecorder()

			handler.Routes().ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, tt.wantStatus, response.Body.String())
			}
			if called != tt.wantCall {
				t.Errorf("list called = %t, want %t", called, tt.wantCall)
			}
			var got errorResponse
			if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if got.Error.Code != tt.wantCode {
				t.Errorf("error code = %q, want %q", got.Error.Code, tt.wantCode)
			}
		})
	}
}

func TestHandlerGetActivityErrors(t *testing.T) {
	activityID := uuid.New()

	tests := []struct {
		name       string
		path       string
		getErr     error
		wantStatus int
		wantCode   string
		wantGet    bool
	}{
		{
			name:       "invalid activity ID",
			path:       "/api/v1/activities/not-a-uuid",
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_request",
		},
		{
			name:       "activity not found",
			path:       "/api/v1/activities/" + activityID.String(),
			getErr:     application.ErrActivityNotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   "not_found",
			wantGet:    true,
		},
		{
			name:       "application error",
			path:       "/api/v1/activities/" + activityID.String(),
			getErr:     errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
			wantGet:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getCalled := false
			getter := fakeActivityGetter{
				execute: func(_ context.Context, _ uuid.UUID) (application.ActivityDetails, error) {
					getCalled = true
					return application.ActivityDetails{}, tt.getErr
				},
			}

			handler := NewHandler(unexpectedActivitySubmitter(t), getter, nil)
			request := httptest.NewRequest(http.MethodGet, tt.path, nil)
			response := httptest.NewRecorder()

			handler.Routes().ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, tt.wantStatus, response.Body.String())
			}
			if getCalled != tt.wantGet {
				t.Errorf("get called = %t, want %t", getCalled, tt.wantGet)
			}

			var got errorResponse
			if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if got.Error.Code != tt.wantCode {
				t.Errorf("error code = %q, want %q", got.Error.Code, tt.wantCode)
			}
		})
	}
}

func unexpectedActivitySubmitter(t *testing.T) ActivitySubmitter {
	t.Helper()
	return fakeActivitySubmitter{
		execute: func(_ context.Context, _ domain.Activity) (application.ActivityReceipt, error) {
			t.Fatal("activity submitter was called unexpectedly")
			return application.ActivityReceipt{}, nil
		},
	}
}

func unexpectedActivityGetter(t *testing.T) ActivityGetter {
	t.Helper()
	return fakeActivityGetter{
		execute: func(_ context.Context, _ uuid.UUID) (application.ActivityDetails, error) {
			t.Fatal("activity getter was called unexpectedly")
			return application.ActivityDetails{}, nil
		},
	}
}

func validCreateActivityJSON(activityID uuid.UUID, schemaVersion int) string {
	return fmt.Sprintf(`{
		"id": %q,
		"started_at": "2026-08-21T08:00:00Z",
		"finished_at": "2026-08-21T09:40:00Z",
		"steps": 8420,
		"pauses": [],
		"device_timezone": "Europe/Moscow",
		"schema_version": %d
	}`, activityID, schemaVersion)
}
