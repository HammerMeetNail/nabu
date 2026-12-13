package chore

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

type Chore struct {
	ID                int64     `json:"id"`
	HouseholdID       int64     `json:"householdId"`
	Name              string    `json:"name"`
	Icon              string    `json:"icon"`
	Color             string    `json:"color"`
	SortOrder         int       `json:"sortOrder"`
	Category          string    `json:"category"`
	IsPredefined      bool      `json:"isPredefined"`
	PredefinedKey     string    `json:"predefinedKey"`
	CreatedBy         *int64    `json:"createdBy"`
	CreatedAt         time.Time `json:"createdAt"`
	IndicatorLabels   []string  `json:"indicatorLabels"`
	IndicatorDefaults []string  `json:"indicatorDefaults"`
	// IndicatorOptions holds per-type settings keyed by indicator label; a
	// label without settings is absent. See IndicatorOption.
	IndicatorOptions    map[string]IndicatorOption `json:"indicatorOptions"`
	HasVolumeML         bool                       `json:"hasVolumeML"`
	FollowUpEnabled     bool                       `json:"followUpEnabled"`
	LastFollowUpMinutes int                        `json:"lastFollowUpMinutes"`
	HasRating           bool                       `json:"hasRating"`
	// MetricType is the explicit per-chore metric configuration (Phase 3):
	// "none" | "amount" | "rating" | "duration". It generalizes the older
	// HasVolumeML/HasRating booleans, which are kept in sync (see SyncMetricFlags)
	// for backward compatibility with the stats/log layers.
	MetricType string `json:"metricType"`
	// MetricUnit is the display unit label for an "amount" metric (e.g. "mL",
	// "oz", "g", "min"). Empty for non-amount metrics.
	MetricUnit string `json:"metricUnit"`
	// Subjects is an optional list of subject tags for this chore (e.g. twin
	// names), used to distinguish which subject a log is about (Phase 5.5).
	Subjects []string `json:"subjects"`
	// Visibility controls who can see the chore. "household" (default) is
	// visible to all household members; "admins" is visible only to owners and
	// admins (private household tasks).
	Visibility string `json:"visibility"`
	// TemplateKey is the template a pack's own activity started from ("Feed
	// Baby" for "Feed Ada"). Such an activity is a custom task, so no template
	// change reaches it, but Stats still knows a baby's feeds by it. A shared
	// or seeded activity's template is its PredefinedKey (see Template).
	TemplateKey string `json:"templateKey"`
	// NamedFor is the name of the baby or pet a pack made its own activity
	// for ("Ada" for "Feed Ada"), which a rename keeps. Stats gives each baby
	// a card. Empty for every other activity.
	NamedFor string `json:"namedFor"`
	// DefaultName is the name a pack gave a named activity before those became
	// custom tasks; Restore default returns such an activity to it. Packs no
	// longer set it. Empty means the template's name.
	DefaultName string `json:"-"`
}

// Template returns the predefined template the activity started from, its
// own or a pack's, or "" for one a member made.
func (c Chore) Template() string {
	if c.TemplateKey != "" {
		return c.TemplateKey
	}
	return c.PredefinedKey
}

// MarshalJSON encodes nil list fields as [] so clients can decode them into
// non-optional arrays, and templateKey as the activity's Template.
func (c Chore) MarshalJSON() ([]byte, error) {
	type plain Chore
	out := plain(c)
	out.TemplateKey = c.Template()
	out.IndicatorLabels = nilToEmpty(out.IndicatorLabels)
	out.IndicatorDefaults = nilToEmpty(out.IndicatorDefaults)
	out.Subjects = nilToEmpty(out.Subjects)
	if out.IndicatorOptions == nil {
		out.IndicatorOptions = map[string]IndicatorOption{}
	}
	return json.Marshal(out)
}

// IndicatorOption is one type's settings. Hidden leaves the type off new logs;
// logs that used it keep it, and editing one still shows it. Unit gives an
// amount activity's type its own unit ("bites" for solids), whose amounts a
// log records in IndicatorAmounts rather than with the log's unit; empty
// means the log's unit. NoAmount means the type is logged without an amount.
// Choices is a list to pick one from when logging the type (the foods a baby
// eats as solids), which a log records in IndicatorChoices.
type IndicatorOption struct {
	Hidden   bool     `json:"hidden,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	NoAmount bool     `json:"noAmount,omitempty"`
	Choices  []string `json:"choices,omitempty"`
}

func (o IndicatorOption) isZero() bool {
	return !o.Hidden && o.Unit == "" && !o.NoAmount && len(o.Choices) == 0
}

// HasChoice reports whether the type offers choice when logging.
func (o IndicatorOption) HasChoice(choice string) bool {
	for _, c := range o.Choices {
		if c == choice {
			return true
		}
	}
	return false
}

// MaxTypeChoices and MaxTypeChoiceRunes bound a type's choices.
const (
	MaxTypeChoices     = 30
	MaxTypeChoiceRunes = 30
)

// normalizeChoices trims the choices and drops empty and repeated ones,
// keeping their order. It always returns a new slice.
func normalizeChoices(choices []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range choices {
		c = strings.TrimSpace(c)
		if c == "" || seen[strings.ToLower(c)] {
			continue
		}
		seen[strings.ToLower(c)] = true
		out = append(out, c)
	}
	return out
}

// IsHidden reports whether the activity leaves label off new logs.
func (c Chore) IsHidden(label string) bool { return c.IndicatorOptions[label].Hidden }

// NormalizeIndicatorOptions keeps the settings consistent with the rest of
// the activity: settings only for its own labels, units, "no amount" and
// choices only for an amount activity, a liquid unit (mL, oz) meaning the log's own unit,
// and no hidden type among the defaults. Call after NormalizeMetric.
func (c *Chore) NormalizeIndicatorOptions() {
	labels := map[string]bool{}
	for _, label := range c.IndicatorLabels {
		labels[label] = true
	}
	out := map[string]IndicatorOption{}
	for label, opt := range c.IndicatorOptions {
		if !labels[label] {
			continue
		}
		opt.Unit = strings.TrimSpace(opt.Unit)
		opt.Choices = normalizeChoices(opt.Choices)
		if !c.HasVolumeML {
			opt.Unit, opt.NoAmount, opt.Choices = "", false, nil
		}
		switch strings.ToLower(opt.Unit) {
		case "ml", "oz":
			opt.Unit = ""
		}
		if opt.NoAmount {
			opt.Unit = ""
		}
		if !opt.isZero() {
			out[label] = opt
		}
	}
	c.IndicatorOptions = out
	if len(c.IndicatorDefaults) > 0 {
		defaults := make([]string, 0, len(c.IndicatorDefaults))
		for _, label := range c.IndicatorDefaults {
			if !out[label].Hidden {
				defaults = append(defaults, label)
			}
		}
		c.IndicatorDefaults = defaults
	}
}

// Metric type constants for Chore.MetricType.
const (
	MetricNone     = "none"
	MetricAmount   = "amount"
	MetricRating   = "rating"
	MetricDuration = "duration"
)

// Visibility constants for Chore.Visibility.
const (
	VisibilityHousehold = "household"
	VisibilityAdmins    = "admins"
)

// ValidVisibility reports whether v is a recognized visibility value.
func ValidVisibility(v string) bool {
	return v == VisibilityHousehold || v == VisibilityAdmins
}

// ValidMetricType reports whether t is a recognized metric type.
func ValidMetricType(t string) bool {
	switch t {
	case MetricNone, MetricAmount, MetricRating, MetricDuration:
		return true
	}
	return false
}

// NormalizeVisibility fills in the default visibility when unset and validates it.
func (c *Chore) NormalizeVisibility() {
	if c.Visibility == "" {
		c.Visibility = VisibilityHousehold
	}
	if !ValidVisibility(c.Visibility) {
		c.Visibility = VisibilityHousehold
	}
}

// NormalizeMetric fills in a default metric configuration, deriving it from the
// legacy HasVolumeML/HasRating flags when MetricType is unset, then re-syncs the
// legacy flags so both representations agree. Call before persisting a chore.
func (c *Chore) NormalizeMetric() {
	if c.MetricType == "" || !ValidMetricType(c.MetricType) {
		switch {
		case c.HasVolumeML:
			c.MetricType = MetricAmount
			if c.MetricUnit == "" {
				c.MetricUnit = "mL"
			}
		case c.HasRating:
			c.MetricType = MetricRating
		default:
			c.MetricType = MetricNone
		}
	}
	switch c.MetricType {
	case MetricAmount:
		if c.MetricUnit == "" {
			c.MetricUnit = "mL"
		}
	default:
		c.MetricUnit = ""
	}
	// Keep the legacy flags in lockstep so downstream readers stay correct.
	c.HasVolumeML = c.MetricType == MetricAmount
	c.HasRating = c.MetricType == MetricRating
}

type Store interface {
	CreateChore(ctx context.Context, chore Chore) (Chore, error)
	GetChore(ctx context.Context, id int64) (Chore, error)
	ListChores(ctx context.Context, householdID int64) ([]Chore, error)
	UpdateChore(ctx context.Context, chore Chore) error
	DeleteChore(ctx context.Context, id int64) error
	ReorderChores(ctx context.Context, householdID int64, choreIDs []int64) error
	SeedPredefinedChores(ctx context.Context, householdID int64) error
	// AddPackChores inserts predefined activities, skipping any whose name the
	// household already uses, and returns the ones it added.
	AddPackChores(ctx context.Context, householdID int64, chores []Chore) ([]Chore, error)
}
