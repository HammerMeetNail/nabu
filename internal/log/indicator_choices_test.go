package log_test

import (
	"context"
	"encoding/json"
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

func (f feedFixture) logChoice(t *testing.T, minute int, indicators []string, amounts map[string]chorelog.TypedAmount, choices chorelog.Choices) chorelog.ChoreLog {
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

// A log keeps the choices of each of its types, trimmed, once each and in
// the order they were picked; choices for a type it doesn't have are dropped.
func TestChoicesAreSavedForTheLogsTypes(t *testing.T) {
	f := newFeedFixture(t, nil)
	saved := f.logChoice(t, 0, []string{solids}, bitesOf(3), chorelog.Choices{solids: {" carrot ", "chicken", "carrot"}, formula: {"brand"}})
	got, err := f.store.GetLog(f.ctx, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.IndicatorChoices, chorelog.Choices{solids: {"carrot", "chicken"}}) {
		t.Fatalf("choices = %v", got.IndicatorChoices)
	}
	// A choice the type no longer offers is still a log's own: an offline log
	// queued before the list changed keeps what was picked.
	other := f.logChoice(t, 1, []string{solids}, nil, chorelog.Choices{solids: {"kiwi"}})
	if !reflect.DeepEqual(other.IndicatorChoices, chorelog.Choices{solids: {"kiwi"}}) {
		t.Fatalf("choices = %v", other.IndicatorChoices)
	}
}

// An answer gives a log's choices as lists, and joined, one text per type,
// for apps from before a type could have several; a request may send either.
func TestChoicesAreAnsweredInBothForms(t *testing.T) {
	l := chorelog.ChoreLog{Indicators: []string{solids}, IndicatorChoices: chorelog.Choices{solids: {"carrot", "chicken"}}}
	b, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got["indicatorChoiceLists"], map[string]any{solids: []any{"carrot", "chicken"}}) ||
		!reflect.DeepEqual(got["indicatorChoices"], map[string]any{solids: "carrot, chicken"}) {
		t.Fatalf("answer = %s", b)
	}
	if _, ok := got["indicators"]; !ok {
		t.Fatalf("answer lost the log's other fields: %s", b)
	}
	b, err = json.Marshal(chorelog.ChoreLog{})
	if err != nil || strings.Contains(string(b), "indicatorChoice") {
		t.Fatalf("a log without choices: %s %v", b, err)
	}
	b, err = json.Marshal(chorelog.RecentEntry{Indicators: []string{solids}, IndicatorChoices: chorelog.Choices{solids: {"pear"}}})
	if err != nil || !strings.Contains(string(b), `"indicatorChoiceLists":{"🥣 solids":["pear"]}`) || !strings.Contains(string(b), `"indicatorChoices":{"🥣 solids":"pear"}`) {
		t.Fatalf("recent entry = %s %v", b, err)
	}
	// A type's list wins over its one choice.
	if got := chorelog.ChoicesFromRequest(chorelog.Choices{solids: {"carrot", "chicken"}}, map[string]string{solids: "pear", formula: "brand"}); !reflect.DeepEqual(got, chorelog.Choices{solids: {"carrot", "chicken"}, formula: {"brand"}}) {
		t.Fatalf("from request = %v", got)
	}
	if got := chorelog.ChoicesFromRequest(nil, nil); got != nil {
		t.Fatalf("no choices = %v", got)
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
			Indicators: []string{solids}, IndicatorChoices: chorelog.Choices{solids: {"carrot", choice}},
		})
		if !errors.Is(err, chorelog.ErrInvalidInput) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// Choices for at most as many types as an activity can have, each for a
	// label, and at most as many of a type's as it can offer.
	tooMany := chorelog.Choices{}
	for i := 0; i < 9; i++ {
		tooMany[strconv.Itoa(i)] = []string{"x"}
	}
	var tooManyFoods []string
	for i := 0; i < 31; i++ {
		tooManyFoods = append(tooManyFoods, "food "+strconv.Itoa(i))
	}
	for name, choices := range map[string]chorelog.Choices{
		"too many types": tooMany,
		"too many foods": {solids: tooManyFoods},
		"no label":       {"": {"banana"}},
		"long label":     {strings.Repeat("l", 31): {"banana"}},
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
	saved := f.logChoice(t, 0, []string{solids}, nil, chorelog.Choices{solids: {"banana"}})
	for name, patch := range map[string]chorelog.Patch{
		"list":        {IndicatorChoices: chorelog.Choices{solids: {"banana", strings.Repeat("b", 31)}}},
		"single":      {SingleChoices: map[string]string{solids: strings.Repeat("b", 31)}},
		"many foods":  {IndicatorChoices: chorelog.Choices{solids: tooManyFoods}},
		"empty item":  {IndicatorChoices: chorelog.Choices{solids: {"banana", " "}}},
		"long joined": {SingleChoices: map[string]string{solids: "banana, " + strings.Repeat("b", 31)}},
	} {
		patch.ActorID, patch.Fields = 1, chorelog.LogFields{"indicatorChoices": true}
		err := f.svc.UpdateLog(f.ctx, saved.ID, f.hh, nil, "", []string{solids}, nil, nil, nil, nil, nil, nil, nil, nil, nil, patch)
		if !errors.Is(err, chorelog.ErrInvalidInput) {
			t.Errorf("edit %s: err = %v", name, err)
		}
	}
}

func TestEditingALogKeepsItsChoicesInStep(t *testing.T) {
	f := newFeedFixture(t, nil)
	saved := f.logChoice(t, 0, []string{formula, solids}, bitesOf(3), chorelog.Choices{solids: {"banana"}})
	get := func() chorelog.ChoreLog {
		t.Helper()
		got, err := f.store.GetLog(f.ctx, saved.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	update := func(indicators []string, fields chorelog.LogFields, choices chorelog.Choices) {
		t.Helper()
		err := f.svc.UpdateLog(f.ctx, saved.ID, f.hh, nil, "edited", indicators, nil, nil, nil, nil, nil, nil, nil, nil, nil,
			chorelog.Patch{ActorID: 1, Fields: fields, IndicatorChoices: choices})
		if err != nil {
			t.Fatal(err)
		}
	}
	updateSingle := func(choices map[string]string) {
		t.Helper()
		err := f.svc.UpdateLog(f.ctx, saved.ID, f.hh, nil, "edited", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
			chorelog.Patch{ActorID: 1, Fields: chorelog.LogFields{"indicatorChoices": true}, SingleChoices: choices})
		if err != nil {
			t.Fatal(err)
		}
	}
	// An edit that leaves the choices out (as apps from before them send)
	// keeps them.
	update([]string{formula, solids}, chorelog.LogFields{"note": true, "indicators": true}, nil)
	if got := get().IndicatorChoices; !reflect.DeepEqual(got, chorelog.Choices{solids: {"banana"}}) {
		t.Fatalf("after a note edit: %v", got)
	}
	update(nil, chorelog.LogFields{"indicatorChoices": true}, chorelog.Choices{solids: {"carrot", "chicken"}})
	if got := get().IndicatorChoices; !reflect.DeepEqual(got, chorelog.Choices{solids: {"carrot", "chicken"}}) {
		t.Fatalf("after picking carrot and chicken: %v", got)
	}
	// An app from before lists sends back the joined text it was given when it
	// edits something else: the list stays.
	updateSingle(map[string]string{solids: "carrot, chicken"})
	if got := get().IndicatorChoices; !reflect.DeepEqual(got, chorelog.Choices{solids: {"carrot", "chicken"}}) {
		t.Fatalf("after an older app's edit: %v", got)
	}
	// Picking one food there replaces them.
	updateSingle(map[string]string{solids: "avocado"})
	if got := get().IndicatorChoices; !reflect.DeepEqual(got, chorelog.Choices{solids: {"avocado"}}) {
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
	in.IndicatorChoices = chorelog.Choices{}
	if again, created, err := f.svc.LogChoreIdempotent(f.ctx, in); err != nil || created || again.ID != first.ID {
		t.Fatalf("replay with empty choices: created=%v err=%v", created, err)
	}
	in.IndicatorChoices = chorelog.Choices{solids: {"banana"}}
	if _, _, err := f.svc.LogChoreIdempotent(f.ctx, in); !errors.Is(err, chorelog.ErrIdempotencyConflict) {
		t.Fatalf("different choice under the same key: err = %v", err)
	}
	// Several foods under a key replay as themselves, and other foods conflict.
	in.IdempotencyKey = "queued-foods"
	in.IndicatorChoices = chorelog.Choices{solids: {"carrot", "chicken"}}
	first, created, err = f.svc.LogChoreIdempotent(f.ctx, in)
	if err != nil || !created {
		t.Fatal(created, err)
	}
	if again, created, err := f.svc.LogChoreIdempotent(f.ctx, in); err != nil || created || again.ID != first.ID {
		t.Fatalf("replay of several foods: created=%v err=%v", created, err)
	}
	in.IndicatorChoices = chorelog.Choices{solids: {"carrot"}}
	if _, _, err := f.svc.LogChoreIdempotent(f.ctx, in); !errors.Is(err, chorelog.ErrIdempotencyConflict) {
		t.Fatalf("other foods under the same key: err = %v", err)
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
	f.logChoice(t, 0, []string{solids}, bitesOf(3), chorelog.Choices{solids: {"avocado"}})
	f.logChoice(t, 1, []string{solids}, bitesOf(3), chorelog.Choices{solids: {"banana"}})
	// The same amounts of two foods are two entries.
	want := []chorelog.RecentEntry{
		{Indicators: []string{solids}, IndicatorAmounts: bitesOf(3), IndicatorChoices: chorelog.Choices{solids: {"banana"}}},
		{Indicators: []string{solids}, IndicatorAmounts: bitesOf(3), IndicatorChoices: chorelog.Choices{solids: {"avocado"}}},
	}
	if got := recent(); !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %+v\nwant %+v", got, want)
	}
	// A food the type no longer offers isn't offered again; the rest of the
	// log's foods are.
	f.logChoice(t, 2, []string{solids}, bitesOf(2), chorelog.Choices{solids: {"kiwi", "banana"}})
	want = []chorelog.RecentEntry{
		{Indicators: []string{solids}, IndicatorAmounts: bitesOf(2), IndicatorChoices: chorelog.Choices{solids: {"banana"}}},
		want[0],
	}
	if got := recent(); !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %+v\nwant %+v", got, want)
	}
	// Two foods are another entry than either alone.
	f.logChoice(t, 3, []string{solids}, bitesOf(3), chorelog.Choices{solids: {"banana", "avocado"}})
	want = []chorelog.RecentEntry{
		{Indicators: []string{solids}, IndicatorAmounts: bitesOf(3), IndicatorChoices: chorelog.Choices{solids: {"banana", "avocado"}}},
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
	if !reflect.DeepEqual(l.IndicatorChoices, chorelog.Choices{solids: {"banana", "avocado"}}) {
		t.Fatalf("latest = %+v", l)
	}
	if err := f.svc.UpdateLog(ctx, l.ID, f.hh, nil, "", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		chorelog.Patch{ActorID: 1, Fields: chorelog.LogFields{"indicatorChoices": true}, IndicatorChoices: chorelog.Choices{solids: {"carrot", "chicken"}}}); err != nil {
		t.Fatal(err)
	}
	got, err := f.store.GetLog(ctx, l.ID)
	if err != nil || !reflect.DeepEqual(got.IndicatorChoices, chorelog.Choices{solids: {"carrot", "chicken"}}) {
		t.Fatalf("after edit: %+v %v", got.IndicatorChoices, err)
	}
	// Taking every choice away stores none.
	if err := f.svc.UpdateLog(ctx, l.ID, f.hh, nil, "", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		chorelog.Patch{ActorID: 1, Fields: chorelog.LogFields{"indicatorChoices": true}, IndicatorChoices: chorelog.Choices{}}); err != nil {
		t.Fatal(err)
	}
	if got, err := f.store.GetLog(ctx, l.ID); err != nil || got.IndicatorChoices != nil {
		t.Fatalf("after clearing: %+v %v", got.IndicatorChoices, err)
	}
	// Every read takes a stored choice back, as one choice per type (as logs
	// from before lists keep them) or a list, and an unreadable one is none.
	// FindLog takes any of the day's logs, so each has the choice.
	if _, err := db.ExecContext(ctx, `UPDATE chore_logs SET indicator_choices = '{"🥣 solids":"pear"}' WHERE household_id = $1`, f.hh); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE chore_logs SET idempotency_key = 'choice-key' WHERE id = $1`, l.ID); err != nil {
		t.Fatal(err)
	}
	found, err := f.store.FindLog(ctx, f.hh, f.feed.ID, l.CompletedAt)
	if err != nil || !reflect.DeepEqual(found.IndicatorChoices, chorelog.Choices{solids: {"pear"}}) {
		t.Fatalf("FindLog: %+v %v", found, err)
	}
	byKey, err := f.store.FindLogByIdempotencyKey(ctx, f.hh, "choice-key")
	if err != nil || byKey == nil || !reflect.DeepEqual(byKey.IndicatorChoices, chorelog.Choices{solids: {"pear"}}) {
		t.Fatalf("FindLogByIdempotencyKey: %+v %v", byKey, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE chore_logs SET indicator_choices = '{"🥣 solids":["pear","carrot"]}' WHERE id = $1`, l.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := f.store.GetLog(ctx, l.ID); err != nil || !reflect.DeepEqual(got.IndicatorChoices, chorelog.Choices{solids: {"pear", "carrot"}}) {
		t.Fatalf("a stored list: %+v %v", got.IndicatorChoices, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE chore_logs SET indicator_choices = '[1]' WHERE id = $1`, l.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := f.store.GetLog(ctx, l.ID); err != nil || got.IndicatorChoices != nil {
		t.Fatalf("unreadable choices: %+v %v", got.IndicatorChoices, err)
	}
}
