package postgres

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zrdv/runsom/internal/domain"
)

func TestActivityStoreListActivities(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool := openIsolatedActivityHistory(t, ctx, databaseURL)
	store := NewActivityStore(pool)

	empty, err := store.ListActivities(ctx, 20, 0)
	if err != nil {
		t.Fatalf("list empty activity history: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("empty history length = %d, want 0", len(empty))
	}

	baseTime := time.Date(2026, time.August, 25, 8, 0, 0, 0, time.UTC)
	processingID := uuid.MustParse("00000000-0000-4000-8000-000000000006")
	succeededID := uuid.MustParse("00000000-0000-4000-8000-000000000005")
	notPaidID := uuid.MustParse("00000000-0000-4000-8000-000000000004")
	rejectedID := uuid.MustParse("00000000-0000-4000-8000-000000000003")
	simulatedID := uuid.MustParse("00000000-0000-4000-8000-000000000002")
	pendingID := uuid.MustParse("00000000-0000-4000-8000-000000000001")

	insertHistoryActivity(t, ctx, pool, processingID, baseTime.Add(5*time.Hour), domain.ActivityStatusProcessing, nil, nil)
	// Одинаковый started_at проверяет стабильный второй ключ сортировки id DESC.
	insertHistoryActivity(t, ctx, pool, succeededID, baseTime.Add(5*time.Hour), domain.ActivityStatusAccepted, historyInt64Pointer(5700), nil)
	insertHistoryActivity(t, ctx, pool, notPaidID, baseTime.Add(3*time.Hour), domain.ActivityStatusAccepted, historyInt64Pointer(5600), nil)
	insertHistoryActivity(t, ctx, pool, rejectedID, baseTime.Add(2*time.Hour), domain.ActivityStatusRejected, historyInt64Pointer(1800), nil)
	insertHistoryActivity(t, ctx, pool, simulatedID, baseTime.Add(time.Hour), domain.ActivityStatusSimulated, historyInt64Pointer(6000), historyInt64Pointer(150000))
	insertHistoryActivity(t, ctx, pool, pendingID, baseTime, domain.ActivityStatusAccepted, historyInt64Pointer(5500), nil)

	insertHistoryPayout(t, ctx, pool, succeededID, domain.PayoutStatusSucceeded, historyInt64Pointer(150000), nil)
	insertHistoryPayout(t, ctx, pool, notPaidID, domain.PayoutStatusNotPaid, nil, historyFailurePointer(domain.PayoutFailureInsufficientFunds))
	insertHistoryPayout(t, ctx, pool, pendingID, domain.PayoutStatusPending, nil, nil)

	firstPage, err := store.ListActivities(ctx, 4, 0)
	if err != nil {
		t.Fatalf("list first activity page: %v", err)
	}
	if len(firstPage) != 4 {
		t.Fatalf("first page length = %d, want 4", len(firstPage))
	}
	wantFirstPage := []uuid.UUID{processingID, succeededID, notPaidID, rejectedID}
	for i, wantID := range wantFirstPage {
		if firstPage[i].Activity.ID != wantID {
			t.Errorf("first page activity %d ID = %s, want %s", i, firstPage[i].Activity.ID, wantID)
		}
	}
	if firstPage[0].Status != domain.ActivityStatusProcessing {
		t.Errorf("processing activity was not included")
	}
	if firstPage[1].Payout == nil || firstPage[1].Payout.Status != domain.PayoutStatusSucceeded {
		t.Fatalf("succeeded payout = %+v", firstPage[1].Payout)
	}
	if firstPage[1].Payout.CreditedAmountKopecks == nil || *firstPage[1].Payout.CreditedAmountKopecks != 150000 {
		t.Errorf("credited amount = %v, want 150000", firstPage[1].Payout.CreditedAmountKopecks)
	}
	if firstPage[2].Payout == nil || firstPage[2].Payout.FailureReason == nil || *firstPage[2].Payout.FailureReason != domain.PayoutFailureInsufficientFunds {
		t.Errorf("not-paid payout = %+v", firstPage[2].Payout)
	}
	if firstPage[3].Payout != nil {
		t.Errorf("rejected activity payout = %+v, want nil", firstPage[3].Payout)
	}

	secondPage, err := store.ListActivities(ctx, 4, 4)
	if err != nil {
		t.Fatalf("list second activity page: %v", err)
	}
	if len(secondPage) != 2 {
		t.Fatalf("second page length = %d, want 2", len(secondPage))
	}
	if secondPage[0].Activity.ID != simulatedID || secondPage[1].Activity.ID != pendingID {
		t.Errorf("second page IDs = %s, %s", secondPage[0].Activity.ID, secondPage[1].Activity.ID)
	}
	if secondPage[0].RewardAmountKopecks == nil || *secondPage[0].RewardAmountKopecks != 150000 {
		t.Errorf("simulated reward = %v, want 150000", secondPage[0].RewardAmountKopecks)
	}
	if secondPage[1].Payout == nil || secondPage[1].Payout.Status != domain.PayoutStatusPending {
		t.Errorf("pending payout = %+v", secondPage[1].Payout)
	}
}

func openIsolatedActivityHistory(t *testing.T, ctx context.Context, databaseURL string) *pgxpool.Pool {
	t.Helper()

	adminPool, err := Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(adminPool.Close)

	schemaName := "test_activity_history_" + strings.ReplaceAll(uuid.NewString(), "-", "")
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
			started_at TIMESTAMPTZ NOT NULL,
			finished_at TIMESTAMPTZ NOT NULL,
			pauses JSONB NOT NULL DEFAULT '[]'::jsonb,
			status TEXT NOT NULL,
			server_active_duration_seconds BIGINT,
			reward_amount_kopecks BIGINT
		);
		CREATE TABLE payouts (
			activity_id UUID PRIMARY KEY REFERENCES activities(id),
			status TEXT NOT NULL,
			amount_kopecks BIGINT NOT NULL,
			credited_amount_kopecks BIGINT,
			failure_reason TEXT
		)
	`); err != nil {
		t.Fatalf("create activity history tables: %v", err)
	}

	return pool
}

func insertHistoryActivity(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id uuid.UUID, startedAt time.Time, status domain.ActivityStatus, serverDuration *int64, rewardAmount *int64) {
	t.Helper()
	if _, err := pool.Exec(ctx, `
		INSERT INTO activities (
			id, started_at, finished_at, pauses, status,
			server_active_duration_seconds, reward_amount_kopecks
		)
		VALUES ($1, $2, $3, '[]'::jsonb, $4, $5, $6)
	`, id, startedAt, startedAt.Add(100*time.Minute), status, serverDuration, rewardAmount); err != nil {
		t.Fatalf("insert history activity %s: %v", id, err)
	}
}

func insertHistoryPayout(t *testing.T, ctx context.Context, pool *pgxpool.Pool, activityID uuid.UUID, status domain.PayoutStatus, creditedAmount *int64, failureReason *domain.PayoutFailureReason) {
	t.Helper()
	if _, err := pool.Exec(ctx, `
		INSERT INTO payouts (activity_id, status, amount_kopecks, credited_amount_kopecks, failure_reason)
		VALUES ($1, $2, 150000, $3, $4)
	`, activityID, status, creditedAmount, failureReason); err != nil {
		t.Fatalf("insert history payout for %s: %v", activityID, err)
	}
}

func historyInt64Pointer(value int64) *int64 {
	return &value
}

func historyFailurePointer(value domain.PayoutFailureReason) *domain.PayoutFailureReason {
	return &value
}
