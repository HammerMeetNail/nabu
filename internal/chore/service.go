package chore

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/HammerMeetNail/nabu/internal/audit"
)

type Service struct {
	store       Store
	auditLogger audit.Logger
	memberships MembershipReader
}

// ErrNotAdmin is returned when a visibility mutation requires admin but the
// caller is a regular member.
var ErrNotAdmin = fmt.Errorf("admin access required")

func NewService(store Store) *Service {
	return &Service{store: store, auditLogger: audit.NopLogger{}}
}

// WithMemberships attaches the household membership reader used for visibility
// checks. Nil is allowed for tests that don't need role gating.
func (s *Service) WithMemberships(m MembershipReader) *Service {
	s.memberships = m
	return s
}

// SetMemberships is an alias for WithMemberships for wiring convenience.
func (s *Service) SetMemberships(m MembershipReader) {
	s.memberships = m
}

// SetAuditLogger attaches a sink for chore mutation events. A nil logger is a
// no-op (the service keeps its default NopLogger).
func (s *Service) SetAuditLogger(logger audit.Logger) {
	if logger != nil {
		s.auditLogger = logger
	}
}

func (s *Service) logAudit(ctx context.Context, event string, attrs map[string]string) {
	audit.Emit(ctx, s.auditLogger, event, attrs)
}

func idStr(id int64) string { return strconv.FormatInt(id, 10) }

func (s *Service) CreateChore(ctx context.Context, householdID int64, userID int64, name, icon, color, category string, indicatorLabels, indicatorDefaults []string, followUpEnabled *bool, metricType, metricUnit string, subjects []string) (Chore, error) {
	return s.CreateChoreWithVisibility(ctx, householdID, userID, name, icon, color, category, indicatorLabels, indicatorDefaults, followUpEnabled, metricType, metricUnit, subjects, VisibilityHousehold)
}

func (s *Service) CreateChoreWithVisibility(ctx context.Context, householdID int64, userID int64, name, icon, color, category string, indicatorLabels, indicatorDefaults []string, followUpEnabled *bool, metricType, metricUnit string, subjects []string, visibility string) (Chore, error) {
	return s.CreateChoreWithOptions(ctx, householdID, userID, name, icon, color, category, indicatorLabels, indicatorDefaults, followUpEnabled, metricType, metricUnit, subjects, visibility, nil)
}

// CreateChoreWithOptions is CreateChoreWithVisibility with per-type settings
// (see IndicatorOption); nil means none.
func (s *Service) CreateChoreWithOptions(ctx context.Context, householdID int64, userID int64, name, icon, color, category string, indicatorLabels, indicatorDefaults []string, followUpEnabled *bool, metricType, metricUnit string, subjects []string, visibility string, indicatorOptions map[string]IndicatorOption) (Chore, error) {
	if name == "" {
		return Chore{}, fmt.Errorf("name must not be empty")
	}
	if icon == "" {
		icon = "📋"
	}
	if color == "" {
		color = "#2E86AB"
	}
	if category == "" {
		category = "custom"
	}
	if indicatorLabels == nil {
		indicatorLabels = []string{}
	}
	if indicatorDefaults == nil {
		indicatorDefaults = []string{}
	}
	fu := true
	if followUpEnabled != nil {
		fu = *followUpEnabled
	}
	if !ValidMetricType(metricType) {
		metricType = MetricNone
	}
	if subjects == nil {
		subjects = []string{}
	}
	if visibility == "" {
		visibility = VisibilityHousehold
	}
	if !ValidVisibility(visibility) {
		return Chore{}, fmt.Errorf("invalid visibility: %q", visibility)
	}
	if visibility == VisibilityAdmins {
		if err := s.RequireAdmin(ctx, userID, householdID); err != nil {
			return Chore{}, err
		}
	}
	created, err := s.store.CreateChore(ctx, Chore{
		HouseholdID:       householdID,
		Name:              name,
		Icon:              icon,
		Color:             color,
		Category:          category,
		IsPredefined:      false,
		CreatedBy:         &userID,
		IndicatorLabels:   indicatorLabels,
		IndicatorDefaults: indicatorDefaults,
		FollowUpEnabled:   fu,
		MetricType:        metricType,
		MetricUnit:        metricUnit,
		Subjects:          subjects,
		Visibility:        visibility,
		IndicatorOptions:  indicatorOptions,
	})
	if err != nil {
		return Chore{}, err
	}
	s.logAudit(ctx, "chore.created", map[string]string{
		"household_id": idStr(householdID),
		"chore_id":     idStr(created.ID),
	})
	return created, nil
}

func (s *Service) ListChores(ctx context.Context, householdID int64) ([]Chore, error) {
	return s.store.ListChores(ctx, householdID)
}

func (s *Service) GetChore(ctx context.Context, choreID int64) (Chore, error) {
	return s.store.GetChore(ctx, choreID)
}

func (s *Service) UpdateChore(ctx context.Context, choreID int64, householdID int64, name, icon, color, category string, indicatorLabels, indicatorDefaults []string, followUpEnabled *bool, metricType, metricUnit *string, subjects *[]string) error {
	_, err := s.UpdateChoreWithVisibility(ctx, choreID, householdID, name, icon, color, category, indicatorLabels, indicatorDefaults, followUpEnabled, metricType, metricUnit, subjects, nil, 0)
	return err
}

// UpdateChoreWithVisibility is the visibility-aware update path. visibility may be nil (unchanged).
// userID is the actor for access checks; when 0, visibility checks are skipped for backward compat.
func (s *Service) UpdateChoreWithVisibility(ctx context.Context, choreID int64, householdID int64, name, icon, color, category string, indicatorLabels, indicatorDefaults []string, followUpEnabled *bool, metricType, metricUnit *string, subjects *[]string, visibility *string, userID int64) (Chore, error) {
	return s.UpdateChoreWithOptions(ctx, choreID, householdID, name, icon, color, category, indicatorLabels, indicatorDefaults, followUpEnabled, metricType, metricUnit, subjects, visibility, userID, nil)
}

// UpdateChoreWithOptions is UpdateChoreWithVisibility that also replaces the
// per-type settings when indicatorOptions is non-nil. Left nil, the settings
// stay, less any for a label the update removes.
func (s *Service) UpdateChoreWithOptions(ctx context.Context, choreID int64, householdID int64, name, icon, color, category string, indicatorLabels, indicatorDefaults []string, followUpEnabled *bool, metricType, metricUnit *string, subjects *[]string, visibility *string, userID int64, indicatorOptions map[string]IndicatorOption) (Chore, error) {
	existing, err := s.store.GetChore(ctx, choreID)
	if err != nil {
		return Chore{}, err
	}
	if existing.HouseholdID != householdID {
		return Chore{}, fmt.Errorf("chore not found")
	}
	// Visibility-aware read check: if userID provided, ensure they can view the existing chore.
	// A member requesting PATCH on a private chore should get 404.
	if userID != 0 {
		ok, err := s.CanView(ctx, userID, householdID, existing)
		if err != nil {
			return Chore{}, err
		}
		if !ok {
			return Chore{}, fmt.Errorf("chore not found")
		}
	}
	oldVisibility := existing.Visibility
	if visibility != nil {
		v := *visibility
		if !ValidVisibility(v) {
			return Chore{}, fmt.Errorf("invalid visibility: %q", v)
		}
		if v != existing.Visibility {
			if userID == 0 {
				// No actor supplied - require admin via household check not possible; reject if trying to set admins.
				if v == VisibilityAdmins {
					return Chore{}, ErrNotAdmin
				}
			} else {
				if err := s.RequireAdmin(ctx, userID, householdID); err != nil {
					// Member trying to change visibility while not admin.
					// If they could view the chore (shared case) return 403, else 404 already handled.
					return Chore{}, err
				}
			}
			existing.Visibility = v
		}
	}
	if name != "" {
		existing.Name = name
	}
	if icon != "" {
		existing.Icon = icon
	}
	if color != "" {
		existing.Color = color
	}
	if category != "" {
		existing.Category = category
	}
	if indicatorLabels != nil {
		existing.IndicatorLabels = indicatorLabels
	}
	if indicatorDefaults != nil {
		existing.IndicatorDefaults = indicatorDefaults
	}
	if indicatorOptions != nil {
		existing.IndicatorOptions = indicatorOptions
	}
	if followUpEnabled != nil {
		existing.FollowUpEnabled = *followUpEnabled
	}
	if metricType != nil {
		mt := *metricType
		if !ValidMetricType(mt) {
			return Chore{}, fmt.Errorf("invalid metric type: %q", mt)
		}
		existing.MetricType = mt
		// A change of metric type resets the unit; the caller supplies a new
		// unit for amount metrics via metricUnit.
		existing.MetricUnit = ""
	}
	if metricUnit != nil {
		existing.MetricUnit = *metricUnit
	}
	if subjects != nil {
		s2 := *subjects
		if s2 == nil {
			s2 = []string{}
		}
		existing.Subjects = s2
	}
	existing.NormalizeMetric()
	existing.NormalizeIndicatorOptions()
	if err := s.store.UpdateChore(ctx, existing); err != nil {
		return Chore{}, err
	}
	if visibility != nil && *visibility != oldVisibility {
		s.logAudit(ctx, "chore.visibility_changed", map[string]string{
			"household_id": idStr(householdID),
			"chore_id":     idStr(choreID),
			"from":         oldVisibility,
			"to":           existing.Visibility,
		})
	} else {
		s.logAudit(ctx, "chore.updated", map[string]string{
			"household_id": idStr(householdID),
			"chore_id":     idStr(choreID),
		})
	}
	return existing, nil
}

func (s *Service) DeleteChore(ctx context.Context, choreID int64, householdID int64) error {
	return s.DeleteChoreForUser(ctx, choreID, householdID, 0)
}

// DeleteChoreForUser enforces visibility: caller must be able to view the chore.
func (s *Service) DeleteChoreForUser(ctx context.Context, choreID int64, householdID int64, userID int64) error {
	chore, err := s.store.GetChore(ctx, choreID)
	if err != nil {
		return err
	}
	if chore.HouseholdID != householdID {
		return fmt.Errorf("chore not found")
	}
	if userID != 0 {
		ok, err := s.CanView(ctx, userID, householdID, chore)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("chore not found")
		}
	}
	if chore.IsPredefined {
		return fmt.Errorf("cannot delete predefined chores")
	}
	if err := s.store.DeleteChore(ctx, choreID); err != nil {
		return err
	}
	s.logAudit(ctx, "chore.deleted", map[string]string{
		"household_id": idStr(householdID),
		"chore_id":     idStr(choreID),
	})
	return nil
}

func (s *Service) ReorderChores(ctx context.Context, householdID int64, choreIDs []int64) error {
	if err := s.store.ReorderChores(ctx, householdID, choreIDs); err != nil {
		return err
	}
	s.logAudit(ctx, "chore.reordered", map[string]string{
		"household_id": idStr(householdID),
		"chore_count":  idStr(int64(len(choreIDs))),
	})
	return nil
}

func (s *Service) RestoreDefaultChore(ctx context.Context, choreID int64, householdID int64) error {
	_, err := s.RestoreDefaultChoreForUser(ctx, choreID, householdID, 0)
	return err
}

// RestoreDefaultChoreForUser puts a predefined activity back to its template
// and returns it as restored.
func (s *Service) RestoreDefaultChoreForUser(ctx context.Context, choreID int64, householdID int64, userID int64) (Chore, error) {
	existing, err := s.store.GetChore(ctx, choreID)
	if err != nil {
		return Chore{}, err
	}
	if existing.HouseholdID != householdID {
		return Chore{}, fmt.Errorf("chore not found")
	}
	if userID != 0 {
		ok, err := s.CanView(ctx, userID, householdID, existing)
		if err != nil {
			return Chore{}, err
		}
		if !ok {
			return Chore{}, fmt.Errorf("chore not found")
		}
	}
	if !existing.IsPredefined || existing.PredefinedKey == "" {
		return Chore{}, fmt.Errorf("chore is not a predefined chore")
	}
	pc, ok := templateFor(existing.PredefinedKey)
	if !ok {
		return Chore{}, fmt.Errorf("original predefined chore definition not found")
	}
	vis := existing.Visibility
	existing.Name = pc.Name
	if existing.DefaultName != "" {
		existing.Name = existing.DefaultName
	}
	existing.Icon = pc.Icon
	existing.Color = pc.Color
	existing.Category = pc.Category
	existing.IndicatorLabels = pc.IndicatorLabels
	existing.IndicatorDefaults = pc.IndicatorDefaults
	existing.IndicatorOptions = nil
	existing.HasVolumeML = pc.HasVolumeML
	existing.HasRating = pc.HasRating
	existing.MetricType = pc.MetricType
	existing.MetricUnit = pc.MetricUnit
	existing.NormalizeMetric()
	existing.Visibility = vis
	existing.FollowUpEnabled = true
	if existing.IndicatorLabels == nil {
		existing.IndicatorLabels = []string{}
	}
	if existing.IndicatorDefaults == nil {
		existing.IndicatorDefaults = []string{}
	}
	if err := s.store.UpdateChore(ctx, existing); err != nil {
		return Chore{}, err
	}
	s.logAudit(ctx, "chore.default_restored", map[string]string{
		"household_id": idStr(householdID),
		"chore_id":     idStr(choreID),
	})
	return existing, nil
}

func (s *Service) GetSystemDefaults() []Chore {
	var result []Chore
	for _, pc := range PredefinedChores {
		result = append(result, Chore{
			Name:              pc.Name,
			Icon:              pc.Icon,
			Color:             pc.Color,
			Category:          pc.Category,
			IsPredefined:      true,
			SortOrder:         pc.SortOrder,
			IndicatorLabels:   pc.IndicatorLabels,
			IndicatorDefaults: pc.IndicatorDefaults,
			HasVolumeML:       pc.HasVolumeML,
			HasRating:         pc.HasRating,
			MetricType:        pc.MetricType,
			MetricUnit:        pc.MetricUnit,
			FollowUpEnabled:   true,
			Visibility:        VisibilityHousehold,
		})
	}
	return result
}

// SeedDefaultChores seeds the full predefined set into a household that has
// no predefined activities yet. Otherwise it does nothing, so a household set
// up with packs keeps only the packs it picked.
func (s *Service) SeedDefaultChores(ctx context.Context, householdID int64) error {
	existing, err := s.store.ListChores(ctx, householdID)
	if err != nil {
		return err
	}
	for _, c := range existing {
		if c.IsPredefined {
			return nil
		}
	}
	if err := s.store.SeedPredefinedChores(ctx, householdID); err != nil {
		return err
	}
	s.logAudit(ctx, "chore.defaults_seeded", map[string]string{
		"household_id": idStr(householdID),
	})
	return nil
}

// AddPacks seeds the picked packs into a household and returns the activities
// it added, after the household's existing ones. Activities the household
// already has stay as they are: a shared one (Clean Litter Box) is skipped when
// any activity has its key, even renamed, and a named one when its name is
// taken. It returns a *PackError for a pick the user can correct.
func (s *Service) AddPacks(ctx context.Context, householdID int64, picks []PackPick) ([]Chore, error) {
	planned, err := PlanPacks(picks)
	if err != nil {
		return nil, err
	}
	existing, err := s.store.ListChores(ctx, householdID)
	if err != nil {
		return nil, err
	}
	keys, names := map[string]bool{}, map[string]bool{}
	next := 0
	for _, c := range existing {
		keys[c.PredefinedKey] = true
		names[strings.ToLower(c.Name)] = true
		next = max(next, c.SortOrder+1)
	}
	var add []Chore
	for _, c := range planned {
		if names[strings.ToLower(c.Name)] || (c.Name == c.PredefinedKey && keys[c.PredefinedKey]) {
			continue
		}
		c.HouseholdID = householdID
		c.SortOrder = next + len(add)
		add = append(add, c)
	}
	added, err := s.store.AddPackChores(ctx, householdID, add)
	if err != nil {
		return nil, err
	}
	packKeys := make([]string, 0, len(picks))
	for _, p := range picks {
		packKeys = append(packKeys, p.Key)
	}
	s.logAudit(ctx, "chore.packs_added", map[string]string{
		"household_id": idStr(householdID),
		"packs":        strings.Join(packKeys, ","),
		"added":        strconv.Itoa(len(added)),
	})
	return added, nil
}

// PredefinedChores is the full set seed-defaults seeds. New activities go in
// packs (packs.go); this list stays as households created before packs got it.
var PredefinedChores = []Chore{
	{Name: "Feed Cats", Icon: "🐱", Color: "#F59E0B", Category: "feeding", SortOrder: 0},
	{Name: "Feed Baby", Icon: "🍼", Color: "#EC4899", Category: "feeding", SortOrder: 1, HasVolumeML: true, MetricType: MetricAmount, MetricUnit: "mL", IndicatorLabels: []string{"🍼 formula", "🤱 breast"}, IndicatorDefaults: []string{"🍼 formula"}},
	{Name: "Change Baby", Icon: "👶", Color: "#8B5CF6", Category: "care", SortOrder: 2, IndicatorLabels: []string{"💩 poo", "💛 pee"}, IndicatorDefaults: []string{"💛 pee"}},
	{Name: "Water Plants", Icon: "🌱", Color: "#10B981", Category: "plants", SortOrder: 3},
	{Name: "Clean Litter Box", Icon: "🧹", Color: "#6366F1", Category: "cleaning", SortOrder: 4},
	{Name: "Take Out Trash", Icon: "🗑️", Color: "#6B7280", Category: "cleaning", SortOrder: 5},
	{Name: "Wash Dishes", Icon: "🍽️", Color: "#3B82F6", Category: "cleaning", SortOrder: 6},
	{Name: "Vacuum", Icon: "🧹", Color: "#06B6D4", Category: "cleaning", SortOrder: 7},
	{Name: "Laundry", Icon: "👕", Color: "#F97316", Category: "cleaning", SortOrder: 8},
	{Name: "Walk Dog", Icon: "🐕", Color: "#EF4444", Category: "care", SortOrder: 9},
	{Name: "Make Bed", Icon: "🛏️", Color: "#14B8A6", Category: "cleaning", SortOrder: 10},
	{Name: "Baby Bath", Icon: "🛀", Color: "#60A5FA", Category: "care", SortOrder: 11},
	{Name: "Cat Meds", Icon: "💊", Color: "#A78BFA", Category: "care", SortOrder: 12, HasVolumeML: true, MetricType: MetricAmount, MetricUnit: "mg"},
	{Name: "Read Book", Icon: "📖", Color: "#8B5CF6", Category: "personal", SortOrder: 13, HasRating: true, MetricType: MetricRating},
	{Name: "Baby Meds", Icon: "💊", Color: "#A78BFA", Category: "care", SortOrder: 15, HasVolumeML: true, MetricType: MetricAmount, MetricUnit: "mg"},
	{Name: "Watch Movie", Icon: "🎬", Color: "#EF4444", Category: "personal", SortOrder: 14, HasRating: true, MetricType: MetricRating},
}
