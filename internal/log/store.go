package log

import (
	"context"
	"time"
)

type ChoreLog struct {
	MetricUnit       string         `json:"metricUnit,omitempty"`
	ID               int64          `json:"id"`
	HouseholdID      int64          `json:"householdId"`
	UserID           int64          `json:"userId"`
	ChoreID          int64          `json:"choreId"`
	CompletedAt      time.Time      `json:"completedAt"`
	Title            *string        `json:"title,omitempty"`
	Note             string         `json:"note"`
	Indicators       []string       `json:"indicators"`
	IndicatorVolumes map[string]int `json:"indicatorVolumes,omitempty"`
	// IndicatorAmounts holds the amounts of types with their own unit ("3
	// bites" of solids). IndicatorVolumes holds those in the log's unit, which
	// every volume total adds; these are never added to them.
	IndicatorAmounts map[string]TypedAmount `json:"indicatorAmounts,omitempty"`
	// IndicatorChoices holds what was picked from each type's choices
	// ("carrot" and "chicken" for solids), by type. The answer also gives
	// them joined, as indicatorChoices, to apps from before a type could have
	// several (see MarshalJSON).
	IndicatorChoices Choices   `json:"indicatorChoiceLists,omitempty"`
	SlotHour         *int      `json:"slotHour,omitempty"` // calendar hour (0-23) the log was made from; nil = anytime
	CreatedAt        time.Time `json:"createdAt"`
	LogDate          *string   `json:"-"`
	VolumeML         *int      `json:"volumeML,omitempty"`
	Rating           *int      `json:"rating,omitempty"`
	// DurationSeconds records elapsed time for duration-metric chores (Phase 3),
	// produced e.g. by the duration timer (Phase 5.2). nil = no duration.
	DurationSeconds *int `json:"durationSeconds,omitempty"`
	// Subject optionally tags which of the chore's subjects (e.g. which twin)
	// this log is about (Phase 5.5). nil/empty = untagged.
	Subject *string `json:"subject,omitempty"`
	// IdempotencyKey is a client-generated token used to de-duplicate offline
	// log replays. Never returned to clients. Empty means "no key".
	IdempotencyKey     string `json:"-"`
	IdempotencyActorID int64  `json:"-"`
	IdempotencyHash    string `json:"-"`
}

// TypedAmount is an amount in its own unit.
type TypedAmount struct {
	Amount int    `json:"amount"`
	Unit   string `json:"unit"`
}

type DailySummary struct {
	Date        string         `json:"date"`
	TotalChores int            `json:"totalChores"`
	ChoresDone  int            `json:"choresDone"`
	ByUser      map[int64]int  `json:"byUser"`
	ByCategory  map[string]int `json:"byCategory"`
}

type Store interface {
	CreateLog(ctx context.Context, log ChoreLog) (ChoreLog, error)
	GetLog(ctx context.Context, id int64) (ChoreLog, error)
	UpdateLog(ctx context.Context, log ChoreLog, fields ...LogFields) error
	DeleteLog(ctx context.Context, id int64) error
	FindLog(ctx context.Context, householdID, choreID int64, date time.Time) (*ChoreLog, error)
	ListLogs(ctx context.Context, householdID int64, date time.Time) ([]ChoreLog, error)
	ListLogsRange(ctx context.Context, householdID int64, start, end time.Time) ([]ChoreLog, error)
	// ListLogUserIDs returns the distinct authors of logs retained by a household.
	ListLogUserIDs(ctx context.Context, householdID int64) ([]int64, error)
	// ListUserLogs returns every log the user recorded, in any household,
	// oldest first (the account holder's own-data export).
	ListUserLogs(ctx context.Context, userID int64) ([]ChoreLog, error)
	// LatestPerChore returns the most recent log for each chore in the household.
	// Keys are chore IDs; chores with no logs are absent from the map.
	LatestPerChore(ctx context.Context, householdID int64) (map[int64]ChoreLog, error)
	RecentAmounts(ctx context.Context, householdID, choreID int64, units ...string) ([]int, error)
	// RecentEntries returns at most limit of the chore's latest logs that have
	// types, in unit's group (AmountUnit), newest first.
	RecentEntries(ctx context.Context, householdID, choreID int64, unit string, limit int) ([]ChoreLog, error)
	// HistoryLogs returns logs between start and end (exclusive), ordered
	// newest-first, and whether older logs exist before start.
	HistoryLogs(ctx context.Context, householdID int64, start, end time.Time) (logs []ChoreLog, hasMore bool, err error)
	// SearchHistoryLogs returns up to limit logs across all of the
	// household's history whose note or title matches query (case-insensitive
	// substring), ordered newest-first.
	SearchHistoryLogs(ctx context.Context, householdID int64, query string, limit int) ([]ChoreLog, error)
	// FindLogByIdempotencyKey returns the log previously created with the given
	// client idempotency key for this household, if any. Used to make offline
	// log replay safe (at-most-once creation per key).
	FindLogByIdempotencyKey(ctx context.Context, householdID int64, key string) (*ChoreLog, error)
}
