package httptransport

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
)

type fakeReadinessChecker struct {
	err error
}

func (checker fakeReadinessChecker) Ping(context.Context) error {
	return checker.err
}

func TestHandlerProtectsAPIWithBearerToken(t *testing.T) {
	token := strings.Repeat("a", 64)
	handler := NewHandler(unexpectedActivitySubmitter(t), unexpectedActivityGetter(t), nil, WithAPIBearerToken(token))

	tests := []struct {
		name          string
		authorization string
		wantStatus    int
	}{
		{name: "missing", wantStatus: http.StatusUnauthorized},
		{name: "wrong scheme", authorization: "Basic " + token, wantStatus: http.StatusUnauthorized},
		{name: "wrong token", authorization: "Bearer wrong", wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/v1/activities/00000000-0000-4000-8000-000000000001", nil)
			request.Header.Set("Authorization", tt.authorization)
			response := httptest.NewRecorder()

			handler.Routes().ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, tt.wantStatus)
			}
			if strings.Contains(response.Body.String(), token) {
				t.Fatal("response contains API token")
			}
		})
	}
}

func TestHandlerAcceptsValidBearerToken(t *testing.T) {
	token := strings.Repeat("b", 64)
	handler := NewHandler(unexpectedActivitySubmitter(t), fakeActivityGetter{
		execute: func(context.Context, uuid.UUID) (application.ActivityDetails, error) {
			return application.ActivityDetails{}, application.ErrActivityNotFound
		},
	}, nil, WithAPIBearerToken(token))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/activities/00000000-0000-4000-8000-000000000001", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()

	handler.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusNotFound, response.Body.String())
	}
}

func TestHandlerDoesNotLogBearerToken(t *testing.T) {
	token := strings.Repeat("c", 64)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	handler := NewHandler(unexpectedActivitySubmitter(t), fakeActivityGetter{
		execute: func(context.Context, uuid.UUID) (application.ActivityDetails, error) {
			return application.ActivityDetails{}, application.ErrActivityNotFound
		},
	}, logger, WithAPIBearerToken(token))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/activities/00000000-0000-4000-8000-000000000001", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()

	handler.Routes().ServeHTTP(response, request)

	if strings.Contains(logs.String(), token) {
		t.Fatal("logs contain API token")
	}
}

func TestHandlerHealthAndReadiness(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		readiness  error
		wantStatus int
		wantBody   string
	}{
		{name: "health does not depend on database", path: "/health", readiness: errors.New("database unavailable"), wantStatus: http.StatusOK, wantBody: `{"status":"ok"}`},
		{name: "ready", path: "/ready", wantStatus: http.StatusOK, wantBody: `{"status":"ok"}`},
		{name: "not ready", path: "/ready", readiness: errors.New("database unavailable"), wantStatus: http.StatusServiceUnavailable, wantBody: `{"status":"unavailable"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewHandler(unexpectedActivitySubmitter(t), unexpectedActivityGetter(t), nil, WithReadinessChecker(fakeReadinessChecker{err: tt.readiness}))
			request := httptest.NewRequest(http.MethodGet, tt.path, nil)
			response := httptest.NewRecorder()

			handler.Routes().ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, tt.wantStatus)
			}
			if strings.TrimSpace(response.Body.String()) != tt.wantBody {
				t.Errorf("body = %q, want %q", response.Body.String(), tt.wantBody)
			}
		})
	}
}
