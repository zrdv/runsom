package dto

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCreateActivityRequestValidate(t *testing.T) {
	startedAt := time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC)
	steps := int64(8420)
	zeroSteps := int64(0)
	schemaVersion := SupportedSchemaVersion

	validRequest := CreateActivityRequest{
		ID:         uuid.New(),
		StartedAt:  startedAt,
		FinishedAt: startedAt.Add(100 * time.Minute),
		Steps:      &steps,
		Pauses: []PauseRequest{
			{
				StartedAt:  startedAt.Add(40 * time.Minute),
				FinishedAt: startedAt.Add(45 * time.Minute),
			},
		},
		DeviceTimeZone: "Europe/Moscow",
		SchemaVersion:  &schemaVersion,
	}

	tests := []struct {
		name    string
		request CreateActivityRequest
		wantErr string
	}{
		{
			name:    "valid request",
			request: validRequest,
		},
		{
			name: "missing id",
			request: func() CreateActivityRequest {
				r := validRequest
				r.ID = uuid.Nil
				return r
			}(),
			wantErr: "id is required",
		},
		{
			name: "missing started_at",
			request: func() CreateActivityRequest {
				r := validRequest
				r.StartedAt = time.Time{}
				return r
			}(),
			wantErr: "started_at is required",
		},
		{
			name: "missing finished_at",
			request: func() CreateActivityRequest {
				r := validRequest
				r.FinishedAt = time.Time{}
				return r
			}(),
			wantErr: "finished_at is required",
		},
		{
			name: "missing steps",
			request: func() CreateActivityRequest {
				r := validRequest
				r.Steps = nil
				return r
			}(),
			wantErr: "steps is required",
		},
		{
			name: "zero steps is technically valid",
			request: func() CreateActivityRequest {
				r := validRequest
				r.Steps = &zeroSteps
				return r
			}(),
		},
		{
			name: "missing pauses",
			request: func() CreateActivityRequest {
				r := validRequest
				r.Pauses = nil
				return r
			}(),
			wantErr: "pauses is required",
		},
		{
			name: "empty pauses is valid",
			request: func() CreateActivityRequest {
				r := validRequest
				r.Pauses = []PauseRequest{}
				return r
			}(),
		},
		{
			name: "missing device_timezone",
			request: func() CreateActivityRequest {
				r := validRequest
				r.DeviceTimeZone = ""
				return r
			}(),
			wantErr: "device_timezone is required",
		},
		{
			name: "missing schema_version",
			request: func() CreateActivityRequest {
				r := validRequest
				r.SchemaVersion = nil
				return r
			}(),
			wantErr: "schema_version is required",
		},
		{
			name: "missing pause started_at",
			request: func() CreateActivityRequest {
				r := validRequest
				r.Pauses = []PauseRequest{
					{FinishedAt: startedAt.Add(45 * time.Minute)},
				}
				return r
			}(),
			wantErr: "pauses[0].started_at is required",
		},
		{
			name: "missing pause finished_at",
			request: func() CreateActivityRequest {
				r := validRequest
				r.Pauses = []PauseRequest{
					{StartedAt: startedAt.Add(40 * time.Minute)},
				}
				return r
			}(),
			wantErr: "pauses[0].finished_at is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.request.Validate()

			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() error = %v, want nil", err)
				}
				return
			}

			if err == nil {
				t.Fatalf("Validate() error = nil, want %q", tt.wantErr)
			}
			if err.Error() != tt.wantErr {
				t.Errorf("Validate() error = %q, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestCreateActivityRequestHasSupportedSchemaVersion(t *testing.T) {
	supported := SupportedSchemaVersion
	unsupported := SupportedSchemaVersion + 1

	tests := []struct {
		name          string
		schemaVersion *int
		want          bool
	}{
		{
			name:          "supported version",
			schemaVersion: &supported,
			want:          true,
		},
		{
			name:          "unsupported version",
			schemaVersion: &unsupported,
			want:          false,
		},
		{
			name:          "missing version",
			schemaVersion: nil,
			want:          false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := CreateActivityRequest{SchemaVersion: tt.schemaVersion}
			if got := request.HasSupportedSchemaVersion(); got != tt.want {
				t.Errorf("HasSupportedSchemaVersion() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestCreateActivityRequestToDomain(t *testing.T) {
	activityID := uuid.New()
	startedAt := time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(100 * time.Minute)
	pauseStartedAt := startedAt.Add(40 * time.Minute)
	pauseFinishedAt := startedAt.Add(45 * time.Minute)
	steps := int64(8420)
	schemaVersion := SupportedSchemaVersion

	request := CreateActivityRequest{
		ID:         activityID,
		StartedAt:  startedAt,
		FinishedAt: finishedAt,
		Steps:      &steps,
		Pauses: []PauseRequest{
			{
				StartedAt:  pauseStartedAt,
				FinishedAt: pauseFinishedAt,
			},
		},
		DeviceTimeZone: "Europe/Moscow",
		SchemaVersion:  &schemaVersion,
	}

	activity := request.ToDomain()

	if activity.ID != activityID {
		t.Errorf("ID = %s, want %s", activity.ID, activityID)
	}
	if !activity.StartedAt.Equal(startedAt) {
		t.Errorf("StartedAt = %v, want %v", activity.StartedAt, startedAt)
	}
	if !activity.FinishedAt.Equal(finishedAt) {
		t.Errorf("FinishedAt = %v, want %v", activity.FinishedAt, finishedAt)
	}
	if activity.Steps != steps {
		t.Errorf("Steps = %d, want %d", activity.Steps, steps)
	}
	if activity.DeviceTimeZone != request.DeviceTimeZone {
		t.Errorf("DeviceTimeZone = %q, want %q", activity.DeviceTimeZone, request.DeviceTimeZone)
	}
	if activity.SchemaVersion != schemaVersion {
		t.Errorf("SchemaVersion = %d, want %d", activity.SchemaVersion, schemaVersion)
	}
	if len(activity.Pauses) != 1 {
		t.Fatalf("Pauses count = %d, want 1", len(activity.Pauses))
	}
	if !activity.Pauses[0].StartedAt.Equal(pauseStartedAt) {
		t.Errorf("Pause StartedAt = %v, want %v", activity.Pauses[0].StartedAt, pauseStartedAt)
	}
	if !activity.Pauses[0].FinishedAt.Equal(pauseFinishedAt) {
		t.Errorf("Pause FinishedAt = %v, want %v", activity.Pauses[0].FinishedAt, pauseFinishedAt)
	}
}
