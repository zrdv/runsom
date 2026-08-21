package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

func TestActivityStoreCreateProcessingActivity(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(pool.Close)

	store := NewActivityStore(pool)
	activityID := uuid.New()
	startedAt := time.Date(2026, time.August, 20, 8, 0, 0, 0, time.UTC)
	activity := domain.Activity{
		ID:         activityID,
		StartedAt:  startedAt,
		FinishedAt: startedAt.Add(100 * time.Minute),
		Steps:      8420,
		Pauses: []domain.Pause{
			{
				StartedAt:  startedAt.Add(40 * time.Minute),
				FinishedAt: startedAt.Add(45 * time.Minute),
			},
		},
		DeviceTimeZone: "Europe/Moscow",
		SchemaVersion:  1,
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()

		if _, err := pool.Exec(cleanupCtx, "DELETE FROM activities WHERE id = $1", activityID); err != nil {
			t.Errorf("delete test activity: %v", err)
		}
	})

	receivedAt, err := store.CreateProcessingActivity(ctx, activity)
	if err != nil {
		t.Fatalf("create processing activity: %v", err)
	}

	if receivedAt.IsZero() {
		t.Error("received_at is zero")
	}

	var (
		gotStartedAt      time.Time
		gotFinishedAt     time.Time
		gotSteps          int64
		gotPausesJSON     []byte
		gotDeviceTimeZone string
		gotSchemaVersion  int
		gotStatus         string
		durationIsNull    bool
		decisionIsNull    bool
		rewardIsNull      bool
	)

	err = pool.QueryRow(ctx, `
		SELECT
			started_at,
			finished_at,
			steps,
			pauses,
			device_time_zone,
			schema_version,
			status,
			server_active_duration_seconds IS NULL,
			decision IS NULL,
			reward_amount_kopecks IS NULL
		FROM activities
		WHERE id = $1
	`, activityID).Scan(
		&gotStartedAt,
		&gotFinishedAt,
		&gotSteps,
		&gotPausesJSON,
		&gotDeviceTimeZone,
		&gotSchemaVersion,
		&gotStatus,
		&durationIsNull,
		&decisionIsNull,
		&rewardIsNull,
	)
	if err != nil {
		t.Fatalf("read created activity: %v", err)
	}

	if !gotStartedAt.Equal(activity.StartedAt) {
		t.Errorf("started_at = %v, want %v", gotStartedAt, activity.StartedAt)
	}
	if !gotFinishedAt.Equal(activity.FinishedAt) {
		t.Errorf("finished_at = %v, want %v", gotFinishedAt, activity.FinishedAt)
	}
	if gotSteps != activity.Steps {
		t.Errorf("steps = %d, want %d", gotSteps, activity.Steps)
	}
	if gotDeviceTimeZone != activity.DeviceTimeZone {
		t.Errorf("device_time_zone = %q, want %q", gotDeviceTimeZone, activity.DeviceTimeZone)
	}
	if gotSchemaVersion != activity.SchemaVersion {
		t.Errorf("schema_version = %d, want %d", gotSchemaVersion, activity.SchemaVersion)
	}
	if gotStatus != "processing" {
		t.Errorf("status = %q, want %q", gotStatus, "processing")
	}
	if !durationIsNull {
		t.Error("server_active_duration_seconds is not NULL")
	}
	if !decisionIsNull {
		t.Error("decision is not NULL")
	}
	if !rewardIsNull {
		t.Error("reward_amount_kopecks is not NULL")
	}

	var gotPauses []domain.Pause
	if err := json.Unmarshal(gotPausesJSON, &gotPauses); err != nil {
		t.Fatalf("decode stored pauses: %v", err)
	}
	if len(gotPauses) != len(activity.Pauses) {
		t.Fatalf("stored pauses count = %d, want %d", len(gotPauses), len(activity.Pauses))
	}
	if !gotPauses[0].StartedAt.Equal(activity.Pauses[0].StartedAt) {
		t.Errorf("pause started_at = %v, want %v", gotPauses[0].StartedAt, activity.Pauses[0].StartedAt)
	}
	if !gotPauses[0].FinishedAt.Equal(activity.Pauses[0].FinishedAt) {
		t.Errorf("pause finished_at = %v, want %v", gotPauses[0].FinishedAt, activity.Pauses[0].FinishedAt)
	}

	receivedAt, err = store.CreateProcessingActivity(ctx, activity)
	if err == nil {
		t.Fatal("creating an activity with the same ID succeeded, want an error")
	}

	if !errors.Is(err, application.ErrActivityAlreadyExists) {
		t.Errorf("error = %v, want ErrActivityAlreadyExists", err)
	}

	if !receivedAt.IsZero() {
		t.Error("received_at is not zero after failed insert")
	}
}
