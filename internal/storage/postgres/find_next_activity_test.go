package postgres

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

func TestActivityStoreFindNextProcessingActivityID(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool := openIsolatedActivityQueue(t, ctx, databaseURL)
	store := NewActivityStore(pool)

	activityID, err := store.FindNextProcessingActivityID(ctx)
	if !errors.Is(err, application.ErrNoActivitiesToProcess) {
		t.Fatalf("empty queue error = %v, want ErrNoActivitiesToProcess", err)
	}
	if activityID != uuid.Nil {
		t.Errorf("empty queue activity ID = %s, want nil UUID", activityID)
	}

	oldestProcessingID := uuid.New()
	newestProcessingID := uuid.New()
	finishedID := uuid.New()
	rows := []struct {
		id         uuid.UUID
		status     domain.ActivityStatus
		receivedAt time.Time
	}{
		{
			id:         finishedID,
			status:     domain.ActivityStatusSimulated,
			receivedAt: time.Date(2026, time.August, 21, 7, 0, 0, 0, time.UTC),
		},
		{
			id:         oldestProcessingID,
			status:     domain.ActivityStatusProcessing,
			receivedAt: time.Date(2026, time.August, 21, 8, 0, 0, 0, time.UTC),
		},
		{
			id:         newestProcessingID,
			status:     domain.ActivityStatusProcessing,
			receivedAt: time.Date(2026, time.August, 21, 9, 0, 0, 0, time.UTC),
		},
	}

	for _, row := range rows {
		if _, err := pool.Exec(ctx, "INSERT INTO activities (id, status, received_at) VALUES ($1, $2, $3)", row.id, row.status, row.receivedAt); err != nil {
			t.Fatalf("insert queue activity: %v", err)
		}
	}

	activityID, err = store.FindNextProcessingActivityID(ctx)
	if err != nil {
		t.Fatalf("find next processing activity: %v", err)
	}
	if activityID != oldestProcessingID {
		t.Errorf("activity ID = %s, want oldest processing activity %s", activityID, oldestProcessingID)
	}
}

func openIsolatedActivityQueue(t *testing.T, ctx context.Context, databaseURL string) *pgxpool.Pool {
	t.Helper()

	adminPool, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(adminPool.Close)

	schemaName := "test_activity_queue_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	schemaIdentifier := pgx.Identifier{schemaName}.Sanitize()
	if _, err := adminPool.Exec(ctx, "CREATE SCHEMA "+schemaIdentifier); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()

		if _, err := adminPool.Exec(cleanupCtx, "DROP SCHEMA "+schemaIdentifier+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse test database URL: %v", err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schemaName

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("create isolated test pool: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, `
		CREATE TABLE activities (
			id UUID PRIMARY KEY,
			status TEXT NOT NULL,
			received_at TIMESTAMPTZ NOT NULL
		)
	`); err != nil {
		t.Fatalf("create test activities table: %v", err)
	}

	return pool
}
