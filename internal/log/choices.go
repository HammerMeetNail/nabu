package log

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HammerMeetNail/nabu/internal/chore"
)

// Choices holds what was picked from each type's choices, by type: a baby's
// solids can be "carrot" and "chicken". A type has at most
// chore.MaxTypeChoices choices, so a log picks at most that many of each.
//
// Before a type could have several, a log kept one per type, as
// indicatorChoices. The API still gives that field, each type's choices
// joined with ", " (JoinedChoices), and still takes it, so an installed app
// that knows only that field keeps showing, saving and editing them.
type Choices map[string][]string

// choiceSeparator joins a type's choices for an app that reads one per type.
// A type's choices are edited as text separated by commas, so none has one.
const choiceSeparator = ", "

// Joined is each type's choices as one text: "carrot, chicken".
func (c Choices) Joined() map[string]string {
	if len(c) == 0 {
		return nil
	}
	out := make(map[string]string, len(c))
	for label, picked := range c {
		out[label] = strings.Join(picked, choiceSeparator)
	}
	return out
}

// single is the choices as one per type, when no type has more than one: a
// submission picked that way digests as it did before types could have
// several. ok is false when a type has several.
func (c Choices) single() (out map[string]string, ok bool) {
	for label, picked := range c {
		switch len(picked) {
		case 0:
		case 1:
			if out == nil {
				out = map[string]string{}
			}
			out[label] = picked[0]
		default:
			return nil, false
		}
	}
	return out, true
}

// ChoicesFromRequest reads a request's choices: indicatorChoiceLists, each
// type's list, and indicatorChoices, one per type, which apps from before
// lists send. Where both name a type, its list wins.
func ChoicesFromRequest(lists Choices, single map[string]string) Choices {
	if len(lists) == 0 && len(single) == 0 {
		return nil
	}
	out := Choices{}
	for label, picked := range single {
		out[label] = []string{picked}
	}
	for label, picked := range lists {
		out[label] = picked
	}
	return out
}

// patchChoices is what an edit leaves a log with. A type an older app sends
// as one text equal to the log's choices joined ("carrot, chicken", as it was
// given them) keeps its list: that app edited something else.
func patchChoices(existing Choices, lists Choices, single map[string]string) Choices {
	out := ChoicesFromRequest(lists, single)
	for label, text := range single {
		if _, listed := lists[label]; listed {
			continue
		}
		if had := existing[label]; len(had) > 1 && strings.TrimSpace(text) == strings.Join(had, choiceSeparator) {
			out[label] = append([]string(nil), had...)
		}
	}
	return out
}

// validateIndicatorChoices checks the choices a log records: at most one
// list per type, each for a type's label, of at most chore.MaxTypeChoices
// choices of 1-30 characters without control characters. A choice need not
// be one the type still offers: a log queued offline keeps what was picked.
func validateIndicatorChoices(choices Choices) error {
	if len(choices) > maxIndicators {
		return fmt.Errorf("%w: too many indicator choices", ErrInvalidInput)
	}
	for label, picked := range choices {
		if utf8.RuneCountInString(label) == 0 || utf8.RuneCountInString(label) > maxIndicatorRunes {
			return fmt.Errorf("%w: indicator choice labels must each be 1-%d characters", ErrInvalidInput, maxIndicatorRunes)
		}
		if len(picked) > chore.MaxTypeChoices {
			return fmt.Errorf("%w: at most %d choices per type", ErrInvalidInput, chore.MaxTypeChoices)
		}
		for _, choice := range picked {
			if n := utf8.RuneCountInString(strings.TrimSpace(choice)); n == 0 || n > chore.MaxTypeChoiceRunes {
				return fmt.Errorf("%w: indicator choices must each be 1-%d characters", ErrInvalidInput, chore.MaxTypeChoiceRunes)
			}
			if strings.IndexFunc(choice, unicode.IsControl) >= 0 {
				return fmt.Errorf("%w: indicator choice contains invalid characters", ErrInvalidInput)
			}
		}
	}
	return nil
}

// trimChoices trims each choice and drops a repeated one, keeping the order
// they were picked in, and drops a type with none.
func trimChoices(choices Choices) Choices {
	var out Choices
	for label, picked := range choices {
		seen := map[string]bool{}
		var kept []string
		for _, choice := range picked {
			choice = strings.TrimSpace(choice)
			if choice == "" || seen[choice] {
				continue
			}
			seen[choice] = true
			kept = append(kept, choice)
		}
		if len(kept) == 0 {
			continue
		}
		if out == nil {
			out = Choices{}
		}
		out[label] = kept
	}
	return out
}

func sameChoices(a, b Choices) bool {
	if len(a) != len(b) {
		return false
	}
	for label, picked := range a {
		other, ok := b[label]
		if !ok || len(other) != len(picked) {
			return false
		}
		for i := range picked {
			if picked[i] != other[i] {
				return false
			}
		}
	}
	return true
}

// decodeChoices reads indicator_choices: each type's list, or one choice per
// type as logs from before lists keep it. NULL or unreadable JSON is none.
func decodeChoices(raw []byte) Choices {
	if len(raw) == 0 {
		return nil
	}
	var stored map[string]json.RawMessage
	if err := json.Unmarshal(raw, &stored); err != nil || len(stored) == 0 {
		return nil
	}
	out := Choices{}
	for label, value := range stored {
		var one string
		if err := json.Unmarshal(value, &one); err == nil {
			out[label] = []string{one}
			continue
		}
		var list []string
		if err := json.Unmarshal(value, &list); err != nil {
			return nil
		}
		out[label] = list
	}
	return trimChoices(out)
}

// MarshalJSON gives a log's choices both as lists (indicatorChoiceLists) and
// joined, one text per type (indicatorChoices), which installed apps read.
// A struct that embeds a ChoreLog gets this method too, which would drop its
// own fields: give it a MarshalJSON of its own (handlers.myDataLog does).
func (l ChoreLog) MarshalJSON() ([]byte, error) {
	type plain ChoreLog
	return json.Marshal(struct {
		plain
		Joined map[string]string `json:"indicatorChoices,omitempty"`
	}{plain(l), l.IndicatorChoices.Joined()})
}

// MarshalJSON gives a recent entry's choices as a log's are.
func (e RecentEntry) MarshalJSON() ([]byte, error) {
	type plain RecentEntry
	return json.Marshal(struct {
		plain
		Joined map[string]string `json:"indicatorChoices,omitempty"`
	}{plain(e), e.IndicatorChoices.Joined()})
}
