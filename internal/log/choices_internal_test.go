package log

import "testing"

// A submission with one choice per type digests as it did before a type
// could have several, so a log queued offline then still replays; several of
// a type's choices digest as a list.
func TestChoicesDigestAsBefore(t *testing.T) {
	in := CreateInput{HouseholdID: 1, ChoreID: 2, Indicators: []string{"solids"}, IndicatorChoices: Choices{"solids": {"banana"}}}
	got, err := in.fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	// The digest of this submission in the release before lists (v0.1.401).
	if before := "d75bcd36046c878dd129d68048676677813b29cc7a688f82e733c83e2c9f7480"; got != before {
		t.Fatalf("digest = %s, was %s", got, before)
	}
	in.IndicatorChoices = Choices{"solids": {"banana", "carrot"}}
	several, err := in.fingerprint()
	if err != nil || several == got {
		t.Fatalf("several = %q, one = %q, %v", several, got, err)
	}
}
