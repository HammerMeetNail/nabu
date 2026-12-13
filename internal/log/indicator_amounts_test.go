package log_test

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/HammerMeetNail/nabu/internal/chore"
	"github.com/HammerMeetNail/nabu/internal/database"
	"github.com/HammerMeetNail/nabu/internal/household"
	chorelog "github.com/HammerMeetNail/nabu/internal/log"
	"github.com/HammerMeetNail/nabu/internal/testdb"
)

const (
	formula = "🍼 formula"
	breast  = "🤱 breast"
	solids  = "🥣 solids"
	snack   = "🍪 snack"
)

type feedFixture struct {
	ctx   context.Context
	hs    *household.MemoryStore
	cs    *chore.MemoryStore
	store chorelog.Store
	svc   *chorelog.Service
	hh    int64
	feed  chore.Chore
}

// newFeedFixture makes a household (owner 1) with a Feed Baby whose solids
// are counted in bites and picked from banana and avocado, whose snack has no amount and whose breast is hidden.
func newFeedFixture(t *testing.T, store chorelog.Store) feedFixture {
	t.Helper()
	ctx := context.Background()
	hs := household.NewMemoryStore()
	hh, err := hs.CreateHousehold(ctx, "Home", "FEED", 1)
	if err != nil {
		t.Fatal(err)
	}
	cs := chore.NewMemoryStore()
	feed, err := cs.CreateChore(ctx, chore.Chore{
		HouseholdID: hh.ID, Name: "Feed Baby", HasVolumeML: true, MetricType: chore.MetricAmount, MetricUnit: "mL",
		IndicatorLabels:   []string{formula, breast, solids, snack},
		IndicatorDefaults: []string{formula},
		IndicatorOptions: map[string]chore.IndicatorOption{
			breast: {Hidden: true}, solids: {Unit: "bites", Choices: []string{"banana", "avocado"}}, snack: {NoAmount: true},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if store == nil {
		store = chorelog.NewMemoryStore()
	}
	return feedFixture{ctx: ctx, hs: hs, cs: cs, store: store, svc: chorelog.NewService(store).WithAccess(cs, hs), hh: hh.ID, feed: feed}
}

func (f feedFixture) log(t *testing.T, minute int, indicators []string, volumes map[string]int, amounts map[string]chorelog.TypedAmount) chorelog.ChoreLog {
	t.Helper()
	at := time.Date(2026, 12, 1, 8, minute, 0, 0, time.UTC)
	saved, _, err := f.svc.LogChoreIdempotent(f.ctx, chorelog.CreateInput{
		HouseholdID: f.hh, ActorID: 1, UserID: 1, ChoreID: f.feed.ID, CompletedAt: &at,
		Indicators: indicators, IndicatorVolumes: volumes, IndicatorAmounts: amounts,
	})
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestOwnUnitAmountsAreSavedApartFromVolumes(t *testing.T) {
	f := newFeedFixture(t, nil)
	saved := f.log(t, 0, []string{formula, solids}, map[string]int{formula: 200},
		map[string]chorelog.TypedAmount{solids: {Amount: 5, Unit: "bites"}, snack: {Amount: 1, Unit: "pieces"}})
	got, err := f.store.GetLog(f.ctx, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.IndicatorVolumes, map[string]int{formula: 200}) {
		t.Fatalf("volumes = %v", got.IndicatorVolumes)
	}
	// The snack wasn't selected, so its amount is dropped.
	if !reflect.DeepEqual(got.IndicatorAmounts, map[string]chorelog.TypedAmount{solids: {Amount: 5, Unit: "bites"}}) {
		t.Fatalf("amounts = %v", got.IndicatorAmounts)
	}
}

func TestOwnUnitAmountsAreValidated(t *testing.T) {
	f := newFeedFixture(t, nil)
	for name, in := range map[string]struct {
		volumes map[string]int
		amounts map[string]chorelog.TypedAmount
	}{
		"both units":   {map[string]int{solids: 5}, map[string]chorelog.TypedAmount{solids: {Amount: 5, Unit: "bites"}}},
		"no unit":      {nil, map[string]chorelog.TypedAmount{solids: {Amount: 5}}},
		"long unit":    {nil, map[string]chorelog.TypedAmount{solids: {Amount: 5, Unit: "thirteen-char"}}},
		"control unit": {nil, map[string]chorelog.TypedAmount{solids: {Amount: 5, Unit: "bi\ntes"}}},
		"negative":     {nil, map[string]chorelog.TypedAmount{solids: {Amount: -1, Unit: "bites"}}},
		"too large":    {nil, map[string]chorelog.TypedAmount{solids: {Amount: 100001, Unit: "bites"}}},
	} {
		_, _, err := f.svc.LogChoreIdempotent(f.ctx, chorelog.CreateInput{
			HouseholdID: f.hh, ActorID: 1, UserID: 1, ChoreID: f.feed.ID,
			Indicators: []string{solids}, IndicatorVolumes: in.volumes, IndicatorAmounts: in.amounts,
		})
		if !errors.Is(err, chorelog.ErrInvalidInput) {
			t.Errorf("%s: err = %v, want invalid input", name, err)
		}
	}
}

func TestPatchKeepsOwnUnitAmountsForTheTypesLeft(t *testing.T) {
	f := newFeedFixture(t, nil)
	saved := f.log(t, 0, []string{formula, solids}, map[string]int{formula: 200},
		map[string]chorelog.TypedAmount{solids: {Amount: 5, Unit: "bites"}})
	patch := func(fields chorelog.LogFields, indicators []string, amounts map[string]chorelog.TypedAmount) chorelog.ChoreLog {
		t.Helper()
		err := f.svc.UpdateLog(f.ctx, saved.ID, f.hh, nil, "", indicators, map[string]int{formula: 200}, nil, nil, nil, nil, nil, nil, nil, nil,
			chorelog.Patch{ActorID: 1, Fields: fields, IndicatorAmounts: amounts})
		if err != nil {
			t.Fatal(err)
		}
		got, err := f.store.GetLog(f.ctx, saved.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	// A note edit, as any app sends it, keeps the amounts.
	if got := patch(chorelog.LogFields{"note": true}, nil, nil); got.IndicatorAmounts[solids].Amount != 5 {
		t.Fatalf("note patch dropped amounts: %v", got.IndicatorAmounts)
	}
	// An app from before own units sends types and volumes, not amounts: the
	// solids amount stays while solids does.
	got := patch(chorelog.LogFields{"indicators": true, "indicatorVolumes": true}, []string{formula, solids}, nil)
	if got.IndicatorAmounts[solids].Amount != 5 {
		t.Fatalf("legacy patch dropped amounts: %v", got.IndicatorAmounts)
	}
	// A new amount replaces it.
	got = patch(chorelog.LogFields{"indicators": true, "indicatorAmounts": true}, []string{formula, solids},
		map[string]chorelog.TypedAmount{solids: {Amount: 8, Unit: "bites"}})
	if got.IndicatorAmounts[solids].Amount != 8 {
		t.Fatalf("amount patch = %v", got.IndicatorAmounts)
	}
	// Taking solids off takes its amount with it, even when the patch says
	// nothing of amounts.
	got = patch(chorelog.LogFields{"indicators": true}, []string{formula}, nil)
	if len(got.IndicatorAmounts) != 0 {
		t.Fatalf("deselected type kept its amount: %v", got.IndicatorAmounts)
	}
	err := f.svc.UpdateLog(f.ctx, saved.ID, f.hh, nil, "", []string{solids}, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		chorelog.Patch{ActorID: 1, Fields: chorelog.LogFields{"indicators": true, "indicatorAmounts": true}, IndicatorAmounts: map[string]chorelog.TypedAmount{solids: {Amount: 3}}})
	if !errors.Is(err, chorelog.ErrInvalidInput) {
		t.Fatalf("amount without unit: err = %v", err)
	}
}

func TestPatchCannotEditAnotherHouseholdsAmounts(t *testing.T) {
	f := newFeedFixture(t, nil)
	saved := f.log(t, 0, []string{solids}, nil, map[string]chorelog.TypedAmount{solids: {Amount: 5, Unit: "bites"}})
	other, err := f.hs.CreateHousehold(f.ctx, "Other", "OTHER", 2)
	if err != nil {
		t.Fatal(err)
	}
	err = f.svc.UpdateLog(f.ctx, saved.ID, other.ID, nil, "", []string{solids}, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		chorelog.Patch{ActorID: 2, Fields: chorelog.LogFields{"indicatorAmounts": true}, IndicatorAmounts: map[string]chorelog.TypedAmount{solids: {Amount: 9, Unit: "bites"}}})
	if err == nil {
		t.Fatal("another household edited the log")
	}
	got, _ := f.store.GetLog(f.ctx, saved.ID)
	if got.IndicatorAmounts[solids].Amount != 5 {
		t.Fatalf("amounts = %v", got.IndicatorAmounts)
	}
}

// An offline submission queued before own units replays against the digest
// recorded for it then: a request without amounts must digest as before.
func TestReplayWithoutAmountsKeepsItsDigest(t *testing.T) {
	f := newFeedFixture(t, nil)
	in := chorelog.CreateInput{HouseholdID: f.hh, ActorID: 1, UserID: 1, ChoreID: f.feed.ID, Indicators: []string{formula}, IdempotencyKey: "queued"}
	first, created, err := f.svc.LogChoreIdempotent(f.ctx, in)
	if err != nil || !created {
		t.Fatal(created, err)
	}
	in.IndicatorAmounts = map[string]chorelog.TypedAmount{}
	again, created, err := f.svc.LogChoreIdempotent(f.ctx, in)
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("replay with empty amounts: created=%v err=%v", created, err)
	}
	in.Indicators = []string{solids}
	in.IndicatorAmounts = map[string]chorelog.TypedAmount{solids: {Amount: 2, Unit: "bites"}}
	if _, _, err := f.svc.LogChoreIdempotent(f.ctx, in); !errors.Is(err, chorelog.ErrIdempotencyConflict) {
		t.Fatalf("different submission under the same key: err = %v", err)
	}
}

func checkRecentEntries(t *testing.T, f feedFixture) {
	t.Helper()
	bites := func(n int) map[string]chorelog.TypedAmount {
		return map[string]chorelog.TypedAmount{solids: {Amount: n, Unit: "bites"}}
	}
	// Oldest first.
	f.log(t, 0, []string{formula}, map[string]int{formula: 90}, nil)                                     // past the two offered
	f.log(t, 1, []string{snack}, nil, nil)                                                               // past the two offered
	f.log(t, 2, []string{solids}, nil, map[string]chorelog.TypedAmount{solids: {Amount: 30, Unit: "g"}}) // old unit: offered without it
	f.log(t, 3, []string{breast}, map[string]int{breast: 60}, nil)                                       // hidden: never offered
	f.log(t, 4, []string{solids, formula}, map[string]int{formula: 200}, bites(4))                       // types in the activity's order
	f.log(t, 5, []string{formula, solids}, map[string]int{formula: 200}, bites(4))                       // same as 4
	f.log(t, 6, []string{"gone"}, nil, nil)                                                              // no longer a type
	f.log(t, 7, []string{}, nil, nil)                                                                    // no types
	entries, err := f.svc.RecentEntries(f.ctx, 1, f.hh, f.feed.ID, "mL")
	if err != nil {
		t.Fatal(err)
	}
	// The two latest distinct entries.
	want := []chorelog.RecentEntry{
		{Indicators: []string{formula, solids}, IndicatorVolumes: map[string]int{formula: 200}, IndicatorAmounts: bites(4)},
		{Indicators: []string{solids}},
	}
	if !reflect.DeepEqual(entries, want) {
		t.Fatalf("entries = %+v\nwant %+v", entries, want)
	}
	// Bare amounts stay as installed apps read them.
	amounts, err := f.svc.RecentAmounts(f.ctx, 1, f.hh, f.feed.ID, "mL")
	// An own-unit amount is never one of them.
	if err != nil || !reflect.DeepEqual(amounts, []int{200, 60, 90}) {
		t.Fatalf("amounts = %v %v", amounts, err)
	}
	// No one outside the household sees them.
	if got, err := f.svc.RecentEntries(f.ctx, 2, f.hh, f.feed.ID, "mL"); err == nil || len(got) != 0 {
		t.Fatalf("outsider got %v", got)
	}
	if got, err := f.svc.RecentEntries(f.ctx, 1, f.hh+1, f.feed.ID, "mL"); err == nil || len(got) != 0 {
		t.Fatalf("foreign household got %v", got)
	}
}

func TestRecentEntriesMemory(t *testing.T) { checkRecentEntries(t, newFeedFixture(t, nil)) }

func TestRecentEntriesPostgres(t *testing.T) {
	db := testdb.New(t)
	ctx := context.Background()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	f := newFeedFixture(t, chorelog.NewPostgresStore(db))
	for _, q := range []string{
		`INSERT INTO households(id,name,invite_code) VALUES(` + strconv.FormatInt(f.hh, 10) + `,'Synthetic','ENTRIES')`,
		`INSERT INTO users(id,email,password_hash,display_name) VALUES(1,'entries@example.invalid','','Test')`,
		`INSERT INTO chores(id,household_id,name) VALUES(` + strconv.FormatInt(f.feed.ID, 10) + `,` + strconv.FormatInt(f.hh, 10) + `,'Feed Baby')`,
		// The read-access check asks PostgreSQL who belongs to the household.
		`INSERT INTO user_households(user_id,household_id,role) VALUES(1,` + strconv.FormatInt(f.hh, 10) + `,'owner')`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	checkRecentEntries(t, f)
	// The amounts survive a round trip through every read.
	latest, err := f.store.LatestPerChore(ctx, f.hh)
	if err != nil {
		t.Fatal(err)
	}
	if l := latest[f.feed.ID]; len(l.Indicators) != 0 {
		t.Fatalf("latest = %+v", l)
	}
	logs, err := f.store.ListLogsRange(ctx, f.hh, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range logs {
		if a, ok := l.IndicatorAmounts[solids]; ok && a == (chorelog.TypedAmount{Amount: 4, Unit: "bites"}) {
			found = true
		}
	}
	if !found {
		t.Fatal("the solids amount didn't come back from PostgreSQL")
	}
}

func TestRecentEntriesAreEmptyWithoutTypes(t *testing.T) {
	f := newFeedFixture(t, nil)
	plain, err := f.cs.CreateChore(f.ctx, chore.Chore{HouseholdID: f.hh, Name: "Meds", HasVolumeML: true, MetricType: chore.MetricAmount, MetricUnit: "mg"})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := f.svc.RecentEntries(f.ctx, 1, f.hh, plain.ID, "")
	if err != nil || len(entries) != 0 || entries == nil {
		t.Fatalf("entries = %#v %v", entries, err)
	}
}
