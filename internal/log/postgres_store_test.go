package log

import (
	"context"
	"database/sql"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresLogStore_CreateLog(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	store := NewPostgresStore(db)

	now := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO chore_logs (household_id, user_id, chore_id, completed_at, note, indicators, slot_hour, log_date, volume_ml, indicator_volumes, rating, title, idempotency_key, duration_seconds, subject, idempotency_actor_id, idempotency_hash, metric_unit, indicator_amounts, indicator_choices) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`)).
		WithArgs(int64(1), int64(1), int64(1), now, "", "[]", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), int64(0), "", "", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "metric_unit"}).AddRow(1, now, ""))

	entry, err := store.CreateLog(context.Background(), ChoreLog{
		HouseholdID: 1, UserID: 1, ChoreID: 1, CompletedAt: now,
	})
	if err != nil {
		t.Fatalf("CreateLog: %v", err)
	}
	if entry.ID != 1 {
		t.Fatalf("ID = %d, want 1", entry.ID)
	}
}

func TestPostgresLogStore_GetLog(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	store := NewPostgresStore(db)

	now := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`SELECT`).WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "household_id", "user_id", "chore_id", "completed_at", "coalesce_note", "coalesce_indicators", "slot_hour", "created_at", "log_date", "volume_ml", "indicator_volumes", "rating", "title", "duration_seconds", "subject", "metric_unit", "indicator_amounts", "indicator_choices"}).
			AddRow(1, 1, 1, 1, now, "", "[]", nil, now, nil, nil, nil, nil, nil, nil, nil, "", nil, nil))

	entry, err := store.GetLog(context.Background(), 1)
	if err != nil {
		t.Fatalf("GetLog: %v", err)
	}
	if entry.ID != 1 {
		t.Fatalf("ID = %d, want 1", entry.ID)
	}
}

func TestPostgresLogStore_GetLogNotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	store := NewPostgresStore(db)

	mock.ExpectQuery(`SELECT`).WithArgs(int64(9)).WillReturnError(sql.ErrNoRows)

	_, err = store.GetLog(context.Background(), 9)
	if err != ErrNotFound {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestPostgresLogStore_DeleteLog(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	store := NewPostgresStore(db)

	mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM chore_logs WHERE id = $1`)).
		WithArgs(int64(1)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err = store.DeleteLog(context.Background(), 1)
	if err != nil {
		t.Fatalf("DeleteLog: %v", err)
	}
}

func TestPostgresLogStore_ListLogs(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	store := NewPostgresStore(db)

	now := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, household_id, user_id, chore_id, completed_at, COALESCE(note,''), COALESCE(indicators,'[]'), slot_hour, created_at, log_date, volume_ml, indicator_volumes::text, rating, COALESCE(title,''), duration_seconds, subject, metric_unit, indicator_amounts::text, indicator_choices::text FROM chore_logs WHERE household_id = $1 AND COALESCE(log_date, (completed_at AT TIME ZONE 'UTC')::date) >= $2::date AND COALESCE(log_date, (completed_at AT TIME ZONE 'UTC')::date) < $3::date ORDER BY completed_at`)).
		WithArgs(int64(1), "2024-01-15", "2024-01-16").
		WillReturnRows(sqlmock.NewRows([]string{"id", "household_id", "user_id", "chore_id", "completed_at", "note", "indicators", "slot_hour", "created_at", "log_date", "volume_ml", "indicator_volumes", "rating", "title", "duration_seconds", "subject", "metric_unit", "indicator_amounts", "indicator_choices"}).
			AddRow(1, 1, 1, 1, now, "", "[]", nil, now, nil, nil, nil, nil, nil, nil, nil, "", nil, nil))

	logs, err := store.ListLogs(context.Background(), 1, now)
	if err != nil {
		t.Fatalf("ListLogs: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("len = %d, want 1", len(logs))
	}
}

func TestPostgresLogStore_ListLogUserIDs(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	store := NewPostgresStore(db)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT DISTINCT user_id FROM chore_logs
		WHERE household_id = $1 AND user_id IS NOT NULL
		ORDER BY user_id`)).
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}).AddRow(2).AddRow(3))

	ids, err := store.ListLogUserIDs(context.Background(), 1)
	if err != nil {
		t.Fatalf("ListLogUserIDs: %v", err)
	}
	if len(ids) != 2 || ids[0] != 2 || ids[1] != 3 {
		t.Fatalf("ids = %v, want [2 3]", ids)
	}
}

func TestPostgresLogStore_LatestPerChore_TiebreakerInOrderBy(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	store := NewPostgresStore(db)

	now := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	// The ORDER BY must include id DESC as a tiebreaker so that when two
	// logs share the same completed_at, the higher-id (newer) row wins
	// when the per-chore lookup selects one row.
	mock.ExpectQuery("(?s).*ORDER BY completed_at DESC, id DESC.*").
		WithArgs(int64(1)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "household_id", "user_id", "chore_id", "completed_at", "coalesce_note", "coalesce_indicators", "slot_hour", "created_at", "log_date", "volume_ml", "indicator_volumes", "rating", "title", "duration_seconds", "subject", "metric_unit", "indicator_amounts", "indicator_choices"}).
			AddRow(2, 1, 1, 5, now, "", "[]", nil, now, nil, nil, nil, nil, nil, nil, nil, "", nil, nil))

	result, err := store.LatestPerChore(context.Background(), 1)
	if err != nil {
		t.Fatalf("LatestPerChore: %v", err)
	}
	if result[5].ID != 2 {
		t.Errorf("LatestPerChore ID = %d, want 2", result[5].ID)
	}
}

func TestPostgresLogStore_ListLogsRange(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	store := NewPostgresStore(db)

	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2024, 1, 8, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, household_id, user_id, chore_id, completed_at, COALESCE(note,''), COALESCE(indicators,'[]'), slot_hour, created_at, log_date, volume_ml, indicator_volumes::text, rating, COALESCE(title,''), duration_seconds, subject, metric_unit, indicator_amounts::text, indicator_choices::text FROM chore_logs WHERE household_id = $1 AND COALESCE(log_date, (completed_at AT TIME ZONE 'UTC')::date) >= $2::date AND COALESCE(log_date, (completed_at AT TIME ZONE 'UTC')::date) < $3::date ORDER BY completed_at`)).
		WithArgs(int64(1), "2024-01-01", "2024-01-08").
		WillReturnRows(sqlmock.NewRows([]string{"id", "household_id", "user_id", "chore_id", "completed_at", "note", "indicators", "slot_hour", "created_at", "log_date", "volume_ml", "indicator_volumes", "rating", "title", "duration_seconds", "subject", "metric_unit", "indicator_amounts", "indicator_choices"}))

	logs, err := store.ListLogsRange(context.Background(), 1, start, end)
	if err != nil {
		t.Fatalf("ListLogsRange: %v", err)
	}
	if len(logs) != 0 {
		t.Fatalf("len = %d, want 0", len(logs))
	}
}
