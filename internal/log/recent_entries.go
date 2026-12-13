package log

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/HammerMeetNail/nabu/internal/chore"
)

// recentEntryScan bounds how many of an activity's latest logs are read to
// find its distinct recent entries.
const recentEntryScan = 40

// maxRecentEntries is how many recent entries a log sheet offers.
const maxRecentEntries = 2

// RecentEntry is one recent log of a type activity as the log sheet offers it
// again: its types, each type's amount in the log's unit (indicatorVolumes,
// canonical mL for liquids), each own-unit amount (indicatorAmounts) and
// each type's choices (indicatorChoiceLists, and joined as indicatorChoices).
type RecentEntry struct {
	Indicators       []string               `json:"indicators"`
	IndicatorVolumes map[string]int         `json:"indicatorVolumes,omitempty"`
	IndicatorAmounts map[string]TypedAmount `json:"indicatorAmounts,omitempty"`
	IndicatorChoices Choices                `json:"indicatorChoiceLists,omitempty"`
}

// RecentEntries returns the activity's latest distinct logs by their types
// and amounts, newest first, for a sheet in unit. Only an activity with types
// has them. A log with a type the activity hides or no longer has is skipped,
// and an amount is kept only while its type still records amounts in that
// unit, and a choice only while its type still offers it, so tapping an entry
// never selects a hidden type, fills an amount in the wrong unit or picks a
// choice the sheet doesn't have.
func (s *Service) RecentEntries(ctx context.Context, actorID, householdID, choreID int64, unit string) ([]RecentEntry, error) {
	if s.chores == nil || s.memberships == nil || actorID <= 0 {
		return nil, ErrNotFound
	}
	c, err := s.chores.GetVisible(ctx, actorID, householdID, choreID)
	if err != nil {
		if errors.Is(err, chore.ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	out := []RecentEntry{}
	if len(c.IndicatorLabels) == 0 {
		return out, nil
	}
	if unit == "" {
		unit = c.MetricUnit
	} else if err := validateUnit(unit); err != nil {
		return nil, err
	}
	logs, err := s.store.RecentEntries(WithReadAccess(ctx, householdID, actorID, map[int64]struct{}{choreID: {}}), householdID, choreID, unit, recentEntryScan)
	if err != nil {
		return nil, err
	}
	order := map[string]int{}
	for i, label := range c.IndicatorLabels {
		order[label] = i
	}
	seen := map[string]bool{}
	for _, l := range logs {
		entry, ok := recentEntry(c, order, l)
		if !ok {
			continue
		}
		key := entryKey(entry)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, entry)
		if len(out) == maxRecentEntries {
			break
		}
	}
	return out, nil
}

func recentEntry(c chore.Chore, order map[string]int, l ChoreLog) (RecentEntry, bool) {
	if len(l.Indicators) == 0 {
		return RecentEntry{}, false
	}
	entry := RecentEntry{Indicators: []string{}}
	for _, label := range l.Indicators {
		if _, ok := order[label]; !ok || c.IsHidden(label) {
			return RecentEntry{}, false
		}
		opt := c.IndicatorOptions[label]
		entry.Indicators = append(entry.Indicators, label)
		var offered []string
		for _, choice := range l.IndicatorChoices[label] {
			if opt.HasChoice(choice) {
				offered = append(offered, choice)
			}
		}
		if len(offered) > 0 {
			if entry.IndicatorChoices == nil {
				entry.IndicatorChoices = Choices{}
			}
			entry.IndicatorChoices[label] = offered
		}
		switch {
		case opt.NoAmount:
		case opt.Unit == "":
			if v, ok := l.IndicatorVolumes[label]; ok && v > 0 && v <= maxVolumeML {
				if entry.IndicatorVolumes == nil {
					entry.IndicatorVolumes = map[string]int{}
				}
				entry.IndicatorVolumes[label] = v
			}
		default:
			if a, ok := l.IndicatorAmounts[label]; ok && a.Amount > 0 && a.Amount <= maxVolumeML && a.Unit == opt.Unit {
				if entry.IndicatorAmounts == nil {
					entry.IndicatorAmounts = map[string]TypedAmount{}
				}
				entry.IndicatorAmounts[label] = a
			}
		}
	}
	sort.SliceStable(entry.Indicators, func(i, j int) bool { return order[entry.Indicators[i]] < order[entry.Indicators[j]] })
	return entry, true
}

// entryKey identifies an entry by its types, choices and amounts. Labels and
// choices can't hold control characters, so they separate the parts.
func entryKey(e RecentEntry) string {
	var b strings.Builder
	for _, label := range e.Indicators {
		b.WriteString(label)
		b.WriteByte(0)
		for _, choice := range e.IndicatorChoices[label] {
			b.WriteString(choice)
			b.WriteByte(1)
		}
		b.WriteByte(0)
		if v, ok := e.IndicatorVolumes[label]; ok {
			b.WriteString(strconv.Itoa(v))
		}
		b.WriteByte(0)
		if a, ok := e.IndicatorAmounts[label]; ok {
			b.WriteString(strconv.Itoa(a.Amount))
			b.WriteByte(0)
			b.WriteString(a.Unit)
		}
		b.WriteByte(1)
	}
	return b.String()
}

// RecentEntries returns the activity's latest logs with types, in unit's
// group (see AmountUnit), newest first.
func (s *MemoryStore) RecentEntries(ctx context.Context, householdID, choreID int64, unit string, limit int) ([]ChoreLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	logs := []ChoreLog{}
	for _, entry := range s.logs {
		if readAllowed(ctx, householdID, entry.ChoreID) && entry.HouseholdID == householdID && entry.ChoreID == choreID &&
			len(entry.Indicators) > 0 && AmountUnit(entry.MetricUnit) == AmountUnit(unit) {
			logs = append(logs, entry)
		}
	}
	sort.Slice(logs, func(i, j int) bool {
		if logs[i].CompletedAt.Equal(logs[j].CompletedAt) {
			return logs[i].ID > logs[j].ID
		}
		return logs[i].CompletedAt.After(logs[j].CompletedAt)
	})
	if len(logs) > limit {
		logs = logs[:limit]
	}
	return logs, nil
}

// RecentEntries reads at most limit logs through the household, chore and
// time index.
func (s *PostgresStore) RecentEntries(ctx context.Context, householdID, choreID int64, unit string, limit int) ([]ChoreLog, error) {
	access, accessArgs := readAccessSQL(ctx, householdID, "chore_logs.chore_id", "chore_logs.household_id", 5)
	rows, err := s.db.QueryContext(ctx, `SELECT `+logColumns+` FROM chore_logs
 WHERE household_id = $1 AND chore_id = $2 AND COALESCE(indicators,'[]') <> '[]'
 AND (CASE WHEN lower(trim(COALESCE(metric_unit,''))) IN ('','ml','oz') THEN 'mL' ELSE metric_unit END) = $3`+access+`
 ORDER BY completed_at DESC, id DESC LIMIT $4`, append([]any{householdID, choreID, AmountUnit(unit), limit}, accessArgs...)...)
	if err != nil {
		return nil, err
	}
	return scanLogRows(rows)
}
