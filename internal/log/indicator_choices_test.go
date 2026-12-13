package log_test

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HammerMeetNail/nabu/internal/database"
	chorelog "github.com/HammerMeetNail/nabu/internal/log"
	"github.com/HammerMeetNail/nabu/internal/testdb"
)

func (f feedFixture) logChoice(t *testing.T, minute int, indicators []string, amounts map[string]chorelog.TypedAmount, choices map[string]string) chorelog.ChoreLog {
	t.Helper()
	at := time.Date(2026, 12, 1, 9, minute, 0, 0, time.UTC)
	saved, _, err := f.svc.LogChoreIdempotent(f.ctx, chorelog.CreateInput{
		HouseholdID: f.hh, ActorID: 1, UserID: 1, ChoreID: f.feed.ID, CompletedAt: &at,
		Indicators: indicators, IndicatorAmounts: amounts, IndicatorChoices: choices,
	})
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func bitesOf(n int) map[string]chorelog.TypedAmount {
	return map[string]chorelog.TypedAmount{solids: {Amount: n, Unit: "bites"}}
}

// A log keeps the choice of each of its types, trimmed; a choice for a type
// it doesn't have is dropped.
func TestChoicesAreSavedForTheLogsTypes(t *testing.T) {
	f := newFeedFixture(t, nil)
	saved := f.logChoice(t, 0, []string{solids}, bitesOf(3), map[string]string{solids: " banana ", formula: "brand"})
	got, err := f.store.GetLog(f.ctx, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.IndicatorChoices, map[string]string{solids: "banana"}) {
		t.Fatalf("choices = %v", got.IndicatorChoices)
	}
	// A choice the type no longer offers is still a log's own: an offline log
	// queued before the list changed keeps what was picked.
	other := f.logChoice(t, 1, []string{solids}, nil, map[string]string{solids: "kiwi"})
	if other.IndicatorChoices[solids] != "kiwi" {
		t.Fatalf("choices = %v", other.IndicatorChoices)
	}
}

func TestInvalidChoicesAreRejected(t *testing.T) {
	f := newFeedFixture(t, nil)
	for name, choice := range map[string]string{
		"empty":    "  ",
		"too long": strings.Repeat("a", 31),
		"control":  "ban\x00ana",
		"newline":  "ban\nana",
	} {
		at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		_, _, err := f.svc.LogChoreIdempotent(f.ctx, chorelog.CreateInput{
			HouseholdID: f.hh, ActorID: 1, UserID: 1, ChoreID: f.feed.ID, CompletedAt: &at,
			Indicators: []string{solids}, IndicatorChoices: map[string]string{solids: choice},
		})
		if !errors.Is(err, chorelog.ErrInvalidInput) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// At most one choice per type an activity can have, each for a label.
	tooMany := map[string]string{}
	for i := 0; i < 9; i++ {
		tooMany[strconv.Itoa(i)] = "x"
	}
	for name, choices := range map[string]map[string]string{
		"too many":   tooMany,
		"no label":   {"": "banana"},
		"long label": {strings.Repeat("l", 31): "banana"},
	} {
		at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		_, _, err := f.svc.LogChoreIdempotent(f.ctx, chorelog.CreateInput{
			HouseholdID: f.hh, ActorID: 1, UserID: 1, ChoreID: f.feed.ID, CompletedAt: &at,
			Indicators: []string{solids}, IndicatorChoices: choices,
		})
		if !errors.Is(err, chorelog.ErrInvalidInput) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	saved := f.logChoice(t, 0, []string{solids}, nil, map[string]string{solids: "banana"})
	err := f.svc.UpdateLog(f.ctx, saved.ID, f.hh, nil, "", []string{solids}, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		chorelog.Patch{ActorID: 1, Fields: chorelog.LogFields{"indicatorChoices": true}, IndicatorChoices: map[string]string{solids: strings.Repeat("b", 31)}})
	if !errors.Is(err, chorelog.ErrInvalidInput) {
		t.Fatalf("edit: err = %v", err)
	}
}

func TestEditingALogKeepsItsChoicesInStep(t *testing.T) {
	f := newFeedFixture(t, nil)
	saved := f.logChoice(t, 0, []string{formula, solids}, bitesOf(3), map[string]string{solids: "banana"})
	get := func() chorelog.ChoreLog {
		t.Helper()
		got, err := f.store.GetLog(f.ctx, saved.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	update := func(indicators []string, fields chorelog.LogFields, choices map[string]string) {
		t.Helper()
		err := f.svc.UpdateLog(f.ctx, saved.ID, f.hh, nil, "edited", indicators, nil, nil, nil, nil, nil, nil, nil, nil, nil,
			chorelog.Patch{ActorID: 1, Fields: fields, IndicatorChoices: choices})
		if err != nil {
			t.Fatal(err)
		}
	}
	// An edit that leaves the choices out (as apps from before them send)
	// keeps them.
	update([]string{formula, solids}, chorelog.LogFields{"note": true, "indicators": true}, nil)
	if got := get().IndicatorChoices; !reflect.DeepEqual(got, map[string]string{solids: "banana"}) {
		t.Fatalf("after a note edit: %v", got)
	}
	update(nil, chorelog.LogFields{"indicatorChoices": true}, map[string]string{solids: "avocado"})
	if got := get().IndicatorChoices; !reflect.DeepEqual(got, map[string]string{solids: "avocado"}) {
		t.Fatalf("after picking avocado: %v", got)
	}
	// Taking solids off the log takes its choice with it.
	update([]string{formula}, chorelog.LogFields{"indicators": true}, nil)
	if got := get().IndicatorChoices; len(got) != 0 {
		t.Fatalf("after removing solids: %v", got)
	}
}

// An offline log queued before choices replays against its digest: a request
// with no choices digests as before, and a different choice is another
// submission.
func TestReplayWithoutChoicesKeepsItsDigest(t *testing.T) {
	f := newFeedFixture(t, nil)
	in := chorelog.CreateInput{HouseholdID: f.hh, ActorID: 1, UserID: 1, ChoreID: f.feed.ID, Indicators: []string{solids}, IdempotencyKey: "queued-choice"}
	first, created, err := f.svc.LogChoreIdempotent(f.ctx, in)
	if err != nil || !created {
		t.Fatal(created, err)
	}
	in.IndicatorChoices = map[string]string{}
	if again, created, err := f.svc.LogChoreIdempotent(f.ctx, in); err != nil || created || again.ID != first.ID {
		t.Fatalf("replay with empty choices: created=%v err=%v", created, err)
	}
	in.IndicatorChoices = map[string]string{solids: "banana"}
	if _, _, err := f.svc.LogChoreIdempotent(f.ctx, in); !errors.Is(err, chorelog.ErrIdempotencyConflict) {
		t.Fatalf("different choice under the same key: err = %v", err)
	}
}

func checkRecentChoices(t *testing.T, f feedFixture) {
	t.Helper()
	recent := func() []chorelog.RecentEntry {
		t.Helper()
		entries, err := f.svc.RecentEntries(f.ctx, 1, f.hh, f.feed.ID, "mL")
		if err != nil {
			t.Fatal(err)
		}
		return entries
	}
	f.logChoice(t, 0, []string{solids}, bitesOf(3), map[string]string{solids: "avocado"})
	f.logChoice(t, 1, []string{solids}, bitesOf(3), map[string]string{solids: "banana"})
	// The same amounts of two foods are two entries.
	want := []chorelog.RecentEntry{
		{Indicators: []string{solids}, IndicatorAmounts: bitesOf(3), IndicatorChoices: map[string]string{solids: "banana"}},
		{Indicators: []string{solids}, IndicatorAmounts: bitesOf(3), IndicatorChoices: map[string]string{solids: "avocado"}},
	}
	if got := recent(); !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %+v\nwant %+v", got, want)
	}
	// A food the type no longer offers isn't offered again.
	f.logChoice(t, 2, []string{solids}, bitesOf(2), map[string]string{solids: "kiwi"})
	want = []chorelog.RecentEntry{
		{Indicators: []string{solids}, IndicatorAmounts: bitesOf(2)},
		want[0],
	}
	if got := recent(); !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %+v\nwant %+v", got, want)
	}
}

func TestRecentChoicesMemory(t *testing.T) { checkRecentChoices(t, newFeedFixture(t, nil)) }

func TestRecentChoicesPostgres(t *testing.T) {
	db := testdb.New(t)
	ctx := context.Background()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	f := newFeedFixture(t, chorelog.NewPostgresStore(db))
	for _, q := range []string{
		`INSERT INTO households(id,name,invite_code) VALUES(` + strconv.FormatInt(f.hh, 10) + `,'Synthetic','CHOICES')`,
		`INSERT INTO users(id,email,password_hash,display_name) VALUES(1,'choices@example.invalid','','Test')`,
		`INSERT INTO chores(id,household_id,name) VALUES(` + strconv.FormatInt(f.feed.ID, 10) + `,` + strconv.FormatInt(f.hh, 10) + `,'Feed Baby')`,
		`INSERT INTO user_households(user_id,household_id,role) VALUES(1,` + strconv.FormatInt(f.hh, 10) + `,'owner')`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	checkRecentChoices(t, f)
	// Choices survive every read and an edit.
	latest, err := f.store.LatestPerChore(ctx, f.hh)
	if err != nil {
		t.Fatal(err)
	}
	l := latest[f.feed.ID]
	if l.IndicatorChoices[solids] != "kiwi" {
		t.Fatalf("latest = %+v", l)
	}
	if err := f.svc.UpdateLog(ctx, l.ID, f.hh, nil, "", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		chorelog.Patch{ActorID: 1, Fields: chorelog.LogFields{"indicatorChoices": true}, IndicatorChoices: map[string]string{solids: "banana"}}); err != nil {
		t.Fatal(err)
	}
	got, err := f.store.GetLog(ctx, l.ID)
	if err != nil || got.IndicatorChoices[solids] != "banana" {
		t.Fatalf("after edit: %+v %v", got.IndicatorChoices, err)
	}
	// Taking every choice away stores none.
	if err := f.svc.UpdateLog(ctx, l.ID, f.hh, nil, "", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		chorelog.Patch{ActorID: 1, Fields: chorelog.LogFields{"indicatorChoices": true}, IndicatorChoices: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	if got, err := f.store.GetLog(ctx, l.ID); err != nil || got.IndicatorChoices != nil {
		t.Fatalf("after clearing: %+v %v", got.IndicatorChoices, err)
	}
	// Every read takes a stored choice back, and an unreadable one is none.
	// FindLog takes any of the day's logs, so each has the choice.
	if _, err := db.ExecContext(ctx, `UPDATE chore_logs SET indicator_choices = '{"🥣 solids":"pear"}' WHERE household_id = $1`, f.hh); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE chore_logs SET idempotency_key = 'choice-key' WHERE id = $1`, l.ID); err != nil {
		t.Fatal(err)
	}
	found, err := f.store.FindLog(ctx, f.hh, f.feed.ID, l.CompletedAt)
	if err != nil || found.IndicatorChoices[solids] != "pear" {
		t.Fatalf("FindLog: %+v %v", found, err)
	}
	byKey, err := f.store.FindLogByIdempotencyKey(ctx, f.hh, "choice-key")
	if err != nil || byKey == nil || byKey.IndicatorChoices[solids] != "pear" {
		t.Fatalf("FindLogByIdempotencyKey: %+v %v", byKey, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE chore_logs SET indicator_choices = '[1]' WHERE id = $1`, l.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := f.store.GetLog(ctx, l.ID); err != nil || got.IndicatorChoices != nil {
		t.Fatalf("unreadable choices: %+v %v", got.IndicatorChoices, err)
	}
}
