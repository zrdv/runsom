package postgres

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/zrdv/runsom/internal/domain"
)

// План тестов:

// Empty
// нет activities → []

// WithoutPayout
// activity есть, payout нет → activity не потеряна

// SucceededPayout
// payout есть → status и credited amount прочитаны

// NotPaidPayout
// payout not_paid → failure reason прочитан

// ProcessingExcluded
// processing activity → в результате отсутствует

// PaginationAndOrder
// несколько activities
// limit/offset
// → правильные элементы и порядок

func setupTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	ctx := context.Background()

	container, err := tcpostgres.Run(
		ctx,
		"postgres:16-alpine",
		tcpostgres.WithDatabase("runsom_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}

	testcontainers.CleanupContainer(t, container)

	conn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("get connection string: %v", err)
	}

	db, err := sql.Open("pgx", conn)
	if err != nil {
		t.Fatalf("open database for migrations: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("set goose dialect: %v", err)
	}

	if err := goose.Up(db, "../../../migrations"); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	pool, err := pgxpool.New(ctx, conn)
	if err != nil {
		t.Fatalf("create pgx pool: %v", err)
	}

	t.Cleanup(pool.Close)

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}

	return pool
}

// go test ./internal/storage/postgres -run TestActivityStore_FindNextPageActivities_Empty -v
func TestActivityStore_FindNextPageActivities_Empty(t *testing.T) {
	ctx := context.Background()
	pool := setupTestDB(t)

	store := ActivityStore{
		pool: pool,
	}

	got, err := store.FindNextPageActivities(ctx, 20, 0)
	if err != nil {
		t.Fatalf("FindNextPageActivities() error: %v", err)
	}

	if len(got) != 0 {
		t.Fatalf("expected 0 activities, got %d", len(got))
	}
}

// go test ./internal/storage/postgres -run TestActivityStore_FindNextPageActivities_WithoutPayout -v
func TestActivityStore_FindNextPageActivities_WithoutPayout(t *testing.T) {
	ctx := context.Background()
	pool := setupTestDB(t)

	store := ActivityStore{
		pool: pool,
	}

	const query = `
		INSERT INTO activities (
			id,
			started_at,
			finished_at,
			steps,
			device_time_zone,
			schema_version,
			status,
			decision
		)
		VALUES (
			'00000000-0000-0000-0000-000000000001',
			'2026-08-25 06:00:00+00',
			'2026-08-25 07:00:00+00',
			5000,
			'Europe/Moscow',
			1,
			'accepted',
			'accepted'
		)
	`

	_, err := pool.Exec(ctx, query)
	if err != nil {
		t.Fatalf("insert activity: %v", err)
	}

	got, err := store.FindNextPageActivities(ctx, 20, 0)
	if err != nil {
		t.Fatalf("FindNextPageActivities() error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("expected 1 activity, got %d", len(got))
	}

	activity := got[0]

	if activity.PayoutStatus != nil {
		t.Errorf(
			"expected payout status to be nil, got %s",
			*activity.PayoutStatus,
		)
	}

	if activity.CreditedAmountKopecks != nil {
		t.Errorf(
			"expected credited amount to be nil, got %d",
			*activity.CreditedAmountKopecks,
		)
	}

	if activity.PayoutFailureReason != nil {
		t.Errorf(
			"expected payout failure reason to be nil, got %q",
			*activity.PayoutFailureReason,
		)
	}

	if activity.Activity.Steps != 5000 {
		t.Errorf(
			"expected 5000 steps, got %d",
			activity.Activity.Steps,
		)
	}

	if len(activity.Activity.Pauses) != 0 {
		t.Errorf(
			"expected 0 pauses, got %d",
			len(activity.Activity.Pauses),
		)
	}

	if activity.Decision == nil {
		t.Fatal("expected decision, got nil")
	}

	if string(*activity.Decision) != "accepted" {
		t.Errorf(
			"expected decision %q, got %q",
			"accepted",
			*activity.Decision,
		)
	}
}

// go test ./internal/storage/postgres -run TestActivityStore_FindNextPageActivities_WithPayout -v
func TestActivityStore_FindNextPageActivities_WithPayout(t *testing.T) {
	ctx := context.Background()
	pool := setupTestDB(t)

	store := ActivityStore{
		pool: pool,
	}

	const queryInsertActivity = `
		INSERT INTO activities (
			id,
			started_at,
			finished_at,
			steps,
			device_time_zone,
			schema_version,
			status,
			decision
		)
		VALUES (
			'00000000-0000-0000-0000-000000000001',
			'2026-08-25 06:00:00+00',
			'2026-08-25 07:00:00+00',
			5000,
			'Europe/Moscow',
			1,
			'accepted',
			'accepted'
		)
	`

	_, err := pool.Exec(ctx, queryInsertActivity)
	if err != nil {
		t.Fatalf("insert activity: %v", err)
	}

	const queryInsertPayout = `
		INSERT INTO payouts (
			activity_id,
			status,
			amount_kopecks,
			contract_amount_kopecks,
			credited_amount_kopecks,
			request_id,
			payment_id
		)
		VALUES (
			'00000000-0000-0000-0000-000000000001',
			'succeeded',
			10000,
			10000,
			10000,
			'test-request-1',
			'test-payment-1'
		)
	`
	_, err = pool.Exec(ctx, queryInsertPayout)
	if err != nil {
		t.Fatalf("insert payout: %v", err)
	}

	got, err := store.FindNextPageActivities(ctx, 20, 0)
	if err != nil {
		t.Fatalf("FindNextPageActivities() error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("expected 1 activity, got %d", len(got))
	}

	activity := got[0]

	if activity.PayoutStatus == nil {
		t.Fatal("expected payout status, got nil")
	}

	if *activity.PayoutStatus != domain.PayoutStatusSucceeded {
		t.Errorf(
			"expected payout status %q, got %q",
			domain.PayoutStatusSucceeded,
			*activity.PayoutStatus,
		)
	}

	if activity.CreditedAmountKopecks == nil {
		t.Fatal("expected credited amount, got nil")
	}

	if *activity.CreditedAmountKopecks != 10000 {
		t.Errorf(
			"expected credited amount %d, got %d",
			10000,
			*activity.CreditedAmountKopecks,
		)
	}
}

// go test ./internal/storage/postgres -run TestActivityStore_FindNextPageActivities_NotPaidPayout -v
func TestActivityStore_FindNextPageActivities_NotPaidPayout(t *testing.T) {
	ctx := context.Background()
	pool := setupTestDB(t)

	store := ActivityStore{
		pool: pool,
	}

	const queryInsertActivity = `
		INSERT INTO activities (
			id,
			started_at,
			finished_at,
			steps,
			device_time_zone,
			schema_version,
			status,
			decision
		)
		VALUES (
			'00000000-0000-0000-0000-000000000001',
			'2026-08-25 06:00:00+00',
			'2026-08-25 07:00:00+00',
			5000,
			'Europe/Moscow',
			1,
			'accepted',
			'accepted'
		)
	`

	_, err := pool.Exec(ctx, queryInsertActivity)
	if err != nil {
		t.Fatalf("insert activity: %v", err)
	}

	const queryInsertPayout = `
		INSERT INTO payouts (
			activity_id,
			status,
			amount_kopecks,
			contract_amount_kopecks,
			credited_amount_kopecks,
			request_id,
			payment_id,
			failure_reason,
			provider_error_code
		)
		VALUES (
			'00000000-0000-0000-0000-000000000001',
			'not_paid',
			10000,
			10000,
			NULL,
			'test-request-1',
			NULL,
			'insufficient_funds',
			'no money'
		)
	`
	_, err = pool.Exec(ctx, queryInsertPayout)
	if err != nil {
		t.Fatalf("insert payout: %v", err)
	}

	got, err := store.FindNextPageActivities(ctx, 20, 0)
	if err != nil {
		t.Fatalf("FindNextPageActivities() error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("expected 1 activity, got %d", len(got))
	}

	activity := got[0]

	if activity.PayoutStatus == nil {
		t.Fatal("expected payout status, got nil")
	}

	if *activity.PayoutStatus != domain.PayoutStatusNotPaid {
		t.Errorf(
			"expected payout status %q, got %q",
			domain.PayoutStatusNotPaid,
			*activity.PayoutStatus,
		)
	}

	if activity.CreditedAmountKopecks != nil {
		t.Fatalf("expected credited amount is nil, got %d", *activity.CreditedAmountKopecks)
	}

	if activity.PayoutFailureReason == nil {
		t.Fatal("expected payout failure reason, got nil")
	}

	if *activity.PayoutFailureReason != domain.PayoutFailureInsufficientFunds {
		t.Errorf(
			"expected payout failure reason %q, got %q",
			domain.PayoutFailureInsufficientFunds,
			*activity.PayoutFailureReason,
		)
	}
}

// go test ./internal/storage/postgres -run TestActivityStore_FindNextPageActivities_ProcessingExcluded -v
func TestActivityStore_FindNextPageActivities_ProcessingExcluded(t *testing.T) {
	ctx := context.Background()
	pool := setupTestDB(t)

	store := ActivityStore{
		pool: pool,
	}

	const queryInsertActivity = `
		INSERT INTO activities (
			id,
			started_at,
			finished_at,
			steps,
			device_time_zone,
			schema_version,
			status
		)
		VALUES (
			'00000000-0000-0000-0000-000000000001',
			'2026-08-25 06:00:00+00',
			'2026-08-25 07:00:00+00',
			5000,
			'Europe/Moscow',
			1,
			'processing'
		)
	`

	_, err := pool.Exec(ctx, queryInsertActivity)
	if err != nil {
		t.Fatalf("insert activity: %v", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO activities (
			id,
			started_at,
			finished_at,
			steps,
			device_time_zone,
			schema_version,
			status,
			decision
		)
		VALUES (
			'00000000-0000-0000-0000-000000000002',
			'2026-08-25 08:00:00+00',
			'2026-08-25 09:00:00+00',
			6000,
			'Europe/Moscow',
			1,
			'accepted',
			'accepted'
		)
	`)
	if err != nil {
		t.Fatalf("insert accepted activity: %v", err)
	}

	got, err := store.FindNextPageActivities(ctx, 20, 0)
	if err != nil {
		t.Fatalf("FindNextPageActivities() error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("expected 1 activity, got %d", len(got))
	}

	expectedID := uuid.MustParse(
		"00000000-0000-0000-0000-000000000002",
	)

	if got[0].Activity.ID != expectedID {
		t.Errorf(
			"expected activity %s, got %s",
			expectedID,
			got[0].Activity.ID,
		)
	}
}

// go test ./internal/storage/postgres -run TestActivityStore_FindNextPageActivities_Pagination -v
func TestActivityStore_FindNextPageActivities_Pagination(t *testing.T) {
	ctx := context.Background()
	pool := setupTestDB(t)

	store := ActivityStore{
		pool: pool,
	}

	const queryInsertActivity = `
		INSERT INTO activities (
			id,
			started_at,
			finished_at,
			steps,
			device_time_zone,
			schema_version,
			status,
			decision
		)
		VALUES (
			$1,
			$2,
			$3,
			5000,
			'Europe/Moscow',
			1,
			'accepted',
			'accepted'
		)
	`

	type testActivity struct {
		id         string
		startedAt  time.Time
		finishedAt time.Time
	}

	baseTime := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)

	activities := []testActivity{
		{
			id:         "00000000-0000-0000-0000-000000000001",
			startedAt:  baseTime,
			finishedAt: baseTime.Add(time.Hour),
		},
		{
			id:         "00000000-0000-0000-0000-000000000002",
			startedAt:  baseTime.Add(time.Hour),
			finishedAt: baseTime.Add(2 * time.Hour),
		},
		{
			id:         "00000000-0000-0000-0000-000000000003",
			startedAt:  baseTime.Add(2 * time.Hour),
			finishedAt: baseTime.Add(3 * time.Hour),
		},
		{
			id:         "00000000-0000-0000-0000-000000000004",
			startedAt:  baseTime.Add(3 * time.Hour),
			finishedAt: baseTime.Add(4 * time.Hour),
		},
		{
			id:         "00000000-0000-0000-0000-000000000005",
			startedAt:  baseTime.Add(4 * time.Hour),
			finishedAt: baseTime.Add(5 * time.Hour),
		},
	}

	for _, activity := range activities {
		_, err := pool.Exec(
			ctx,
			queryInsertActivity,
			activity.id,
			activity.startedAt,
			activity.finishedAt,
		)
		if err != nil {
			t.Fatalf("insert activity %s: %v", activity.id, err)
		}
	}

	// Первая страница:
	//
	// ORDER BY started_at DESC:
	// 5, 4, 3, 2, 1
	//
	// LIMIT 2 OFFSET 0:
	// 5, 4
	firstPage, err := store.FindNextPageActivities(ctx, 2, 0)
	if err != nil {
		t.Fatalf("get first page: %v", err)
	}

	if len(firstPage) != 2 {
		t.Fatalf("expected 2 activities on first page, got %d", len(firstPage))
	}

	if firstPage[0].Activity.ID.String() != activities[4].id {
		t.Errorf(
			"expected first activity %s, got %s",
			activities[4].id,
			firstPage[0].Activity.ID,
		)
	}

	if firstPage[1].Activity.ID.String() != activities[3].id {
		t.Errorf(
			"expected second activity %s, got %s",
			activities[3].id,
			firstPage[1].Activity.ID,
		)
	}

	// Вторая страница:
	//
	// LIMIT 2 OFFSET 2:
	// пропускаем 5, 4
	// получаем 3, 2
	secondPage, err := store.FindNextPageActivities(ctx, 2, 2)
	if err != nil {
		t.Fatalf("get second page: %v", err)
	}

	if len(secondPage) != 2 {
		t.Fatalf("expected 2 activities on second page, got %d", len(secondPage))
	}

	if secondPage[0].Activity.ID.String() != activities[2].id {
		t.Errorf(
			"expected first activity %s, got %s",
			activities[2].id,
			secondPage[0].Activity.ID,
		)
	}

	if secondPage[1].Activity.ID.String() != activities[1].id {
		t.Errorf(
			"expected second activity %s, got %s",
			activities[1].id,
			secondPage[1].Activity.ID,
		)
	}

	// Третья страница:
	//
	// LIMIT 2 OFFSET 4:
	// пропускаем 5, 4, 3, 2
	// остаётся только 1
	thirdPage, err := store.FindNextPageActivities(ctx, 2, 4)
	if err != nil {
		t.Fatalf("get third page: %v", err)
	}

	if len(thirdPage) != 1 {
		t.Fatalf("expected 1 activity on third page, got %d", len(thirdPage))
	}

	if thirdPage[0].Activity.ID.String() != activities[0].id {
		t.Errorf(
			"expected activity %s, got %s",
			activities[0].id,
			thirdPage[0].Activity.ID,
		)
	}
}
