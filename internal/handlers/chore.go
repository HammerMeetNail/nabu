package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HammerMeetNail/nabu/internal/chore"
	"github.com/HammerMeetNail/nabu/internal/household"
	"github.com/HammerMeetNail/nabu/internal/middleware"
	"github.com/HammerMeetNail/nabu/internal/schedule"
)

var hexColorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// A household's activities have distinct names; both clients show this as is.
const duplicateChoreName = "An activity with this name already exists."

// validIcon rejects HTML-significant and control characters. Icons are
// rendered in every member's views, so markup in one is a stored injection
// against the whole household even where clients escape it.
func validIcon(icon string) bool {
	if strings.ContainsAny(icon, "<>&\"'`") {
		return false
	}
	for _, r := range icon {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func validateChoreInput(name, icon, color, category string, indicatorLabels, indicatorDefaults []string) (int, string) {
	if utf8.RuneCountInString(name) == 0 {
		return http.StatusBadRequest, "name must not be empty"
	}
	if utf8.RuneCountInString(name) > 60 {
		return http.StatusBadRequest, "name must be 60 characters or fewer"
	}
	if utf8.RuneCountInString(icon) > 8 {
		return http.StatusBadRequest, "icon must be 8 characters or fewer"
	}
	if !validIcon(icon) {
		return http.StatusBadRequest, "icon contains invalid characters"
	}
	if color != "" && !hexColorRe.MatchString(color) {
		return http.StatusBadRequest, "color must be a valid hex color (#RRGGBB)"
	}
	if utf8.RuneCountInString(category) > 30 {
		return http.StatusBadRequest, "category must be 30 characters or fewer"
	}
	if strings.ContainsAny(category, "\x00\n\r\t") {
		return http.StatusBadRequest, "category contains invalid characters"
	}
	if len(indicatorLabels) > 8 {
		return http.StatusBadRequest, "too many indicator labels"
	}
	for _, label := range indicatorLabels {
		if utf8.RuneCountInString(label) == 0 || utf8.RuneCountInString(label) > 30 {
			return http.StatusBadRequest, "indicator labels must be 1-30 characters"
		}
		if strings.ContainsAny(label, "\x00\n\r\t") {
			return http.StatusBadRequest, "indicator label contains invalid characters"
		}
	}
	labelSet := map[string]struct{}{}
	for _, label := range indicatorLabels {
		labelSet[label] = struct{}{}
	}
	for _, label := range indicatorDefaults {
		if _, ok := labelSet[label]; !ok {
			return http.StatusBadRequest, "indicator defaults must be a subset of indicator labels"
		}
	}
	return 0, ""
}

// validateMetric checks a metric type against the closed allowlist and caps the
// unit label. An empty metricType is allowed (treated as "none" downstream).
func validateMetric(metricType, metricUnit string) (int, string) {
	if metricType != "" && !chore.ValidMetricType(metricType) {
		return http.StatusBadRequest, "invalid metric type"
	}
	if utf8.RuneCountInString(metricUnit) > 12 {
		return http.StatusBadRequest, "metric unit must be 12 characters or fewer"
	}
	if strings.ContainsAny(metricUnit, "\x00\n\r\t") {
		return http.StatusBadRequest, "metric unit contains invalid characters"
	}
	return 0, ""
}

// validateIndicatorOptions checks per-type settings: one per label at most,
// keyed by labels the activity has (indicatorLabels, or its current ones when
// the request leaves them unchanged), a unit of at most 12 characters
// without control characters, and at most 30 choices of 1-30 characters
// without control characters. A type has its own unit or no amount, not both.
func validateIndicatorOptions(options map[string]chore.IndicatorOption, indicatorLabels []string) (int, string) {
	if len(options) > 8 {
		return http.StatusBadRequest, "too many indicator options"
	}
	labels := map[string]bool{}
	for _, label := range indicatorLabels {
		labels[label] = true
	}
	for label, opt := range options {
		if !labels[label] {
			return http.StatusBadRequest, "indicator options must be for the activity's indicator labels"
		}
		if utf8.RuneCountInString(opt.Unit) > 12 {
			return http.StatusBadRequest, "indicator units must be 12 characters or fewer"
		}
		if strings.IndexFunc(opt.Unit, unicode.IsControl) >= 0 {
			return http.StatusBadRequest, "indicator unit contains invalid characters"
		}
		if opt.NoAmount && strings.TrimSpace(opt.Unit) != "" {
			return http.StatusBadRequest, "an indicator has either its own unit or no amount"
		}
		if len(opt.Choices) > chore.MaxTypeChoices {
			return http.StatusBadRequest, fmt.Sprintf("an indicator has at most %d choices", chore.MaxTypeChoices)
		}
		for _, choice := range opt.Choices {
			if n := utf8.RuneCountInString(strings.TrimSpace(choice)); n == 0 || n > chore.MaxTypeChoiceRunes {
				return http.StatusBadRequest, fmt.Sprintf("indicator choices must be 1-%d characters", chore.MaxTypeChoiceRunes)
			}
			if strings.IndexFunc(choice, unicode.IsControl) >= 0 {
				return http.StatusBadRequest, "indicator choice contains invalid characters"
			}
		}
	}
	return 0, ""
}

// validateSubjects checks the per-chore subject tags (Phase 5.5).
func validateSubjects(subjects []string) (int, string) {
	if len(subjects) > 8 {
		return http.StatusBadRequest, "too many subjects"
	}
	for _, s := range subjects {
		if utf8.RuneCountInString(s) == 0 || utf8.RuneCountInString(s) > 30 {
			return http.StatusBadRequest, "subjects must be 1-30 characters"
		}
		if strings.ContainsAny(s, "\x00\n\r\t") {
			return http.StatusBadRequest, "subject contains invalid characters"
		}
	}
	return 0, ""
}

type ChoreHandler struct {
	service        *chore.Service
	scheduleStore  scheduleStore
	householdStore householdStore
}

type scheduleStore interface {
	ListByHousehold(ctx context.Context, householdID int64) ([]schedule.ChoreSchedule, error)
	Update(ctx context.Context, s schedule.ChoreSchedule) (schedule.ChoreSchedule, error)
}

type householdStore interface {
	GetMembershipForHousehold(ctx context.Context, userID, householdID int64) (string, error)
}

func NewChoreHandler(service *chore.Service) *ChoreHandler {
	return &ChoreHandler{service: service}
}

func (h *ChoreHandler) WithScheduleStore(s scheduleStore) *ChoreHandler {
	h.scheduleStore = s
	return h
}

func (h *ChoreHandler) WithHouseholdStore(hs householdStore) *ChoreHandler {
	h.householdStore = hs
	return h
}

func (h *ChoreHandler) List(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.CurrentUser(r.Context())
	if user.HouseholdID == nil {
		writeError(w, http.StatusUnauthorized, "no household")
		return
	}

	chores, err := h.service.ListVisible(r.Context(), user.ID, *user.HouseholdID)
	if err != nil {
		writeServerError(w, "failed to load chores", err)
		return
	}

	if chores == nil {
		chores = []chore.Chore{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"chores": chores})
}

func (h *ChoreHandler) Create(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.CurrentUser(r.Context())
	if user.HouseholdID == nil {
		writeError(w, http.StatusUnauthorized, "no household")
		return
	}

	var req struct {
		Name              string                           `json:"name"`
		Icon              string                           `json:"icon"`
		Color             string                           `json:"color"`
		Category          string                           `json:"category"`
		IndicatorLabels   []string                         `json:"indicatorLabels"`
		IndicatorDefaults []string                         `json:"indicatorDefaults"`
		FollowUpEnabled   *bool                            `json:"followUpEnabled"`
		MetricType        string                           `json:"metricType"`
		MetricUnit        string                           `json:"metricUnit"`
		Subjects          []string                         `json:"subjects"`
		Visibility        *string                          `json:"visibility"`
		IndicatorOptions  map[string]chore.IndicatorOption `json:"indicatorOptions"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if code, msg := validateChoreInput(req.Name, req.Icon, req.Color, req.Category, req.IndicatorLabels, req.IndicatorDefaults); code != 0 {
		writeError(w, code, msg)
		return
	}
	if code, msg := validateMetric(req.MetricType, req.MetricUnit); code != 0 {
		writeError(w, code, msg)
		return
	}
	if code, msg := validateSubjects(req.Subjects); code != 0 {
		writeError(w, code, msg)
		return
	}
	if code, msg := validateIndicatorOptions(req.IndicatorOptions, req.IndicatorLabels); code != 0 {
		writeError(w, code, msg)
		return
	}
	vis := chore.VisibilityHousehold
	if req.Visibility != nil {
		if !chore.ValidVisibility(*req.Visibility) {
			writeError(w, http.StatusBadRequest, "invalid visibility")
			return
		}
		vis = *req.Visibility
	}

	created, err := h.service.CreateChoreWithOptions(r.Context(), *user.HouseholdID, user.ID, req.Name, req.Icon, req.Color, req.Category, req.IndicatorLabels, req.IndicatorDefaults, req.FollowUpEnabled, req.MetricType, req.MetricUnit, req.Subjects, vis, req.IndicatorOptions)
	if err != nil {
		if errors.Is(err, chore.ErrNotAdmin) || errors.Is(err, household.ErrNotMember) {
			writeError(w, http.StatusForbidden, "admin access required")
			return
		}
		if strings.Contains(err.Error(), "invalid visibility") {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if errors.Is(err, chore.ErrDuplicateName) {
			writeError(w, http.StatusConflict, duplicateChoreName)
			return
		}
		writeServerError(w, "could not create activity", err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"chore": created})
}

func (h *ChoreHandler) Get(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.CurrentUser(r.Context())
	if !ok || user.HouseholdID == nil {
		writeError(w, http.StatusUnauthorized, "no household")
		return
	}

	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid chore id")
		return
	}

	c, err := h.service.GetVisible(r.Context(), user.ID, *user.HouseholdID, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "chore not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"chore": c})
}

func (h *ChoreHandler) Update(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.CurrentUser(r.Context())
	if !ok || user.HouseholdID == nil {
		writeError(w, http.StatusUnauthorized, "no household")
		return
	}

	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid chore id")
		return
	}

	var req struct {
		Name              string                           `json:"name"`
		Icon              string                           `json:"icon"`
		Color             string                           `json:"color"`
		Category          string                           `json:"category"`
		IndicatorLabels   []string                         `json:"indicatorLabels"`
		IndicatorDefaults []string                         `json:"indicatorDefaults"`
		FollowUpEnabled   *bool                            `json:"followUpEnabled"`
		MetricType        *string                          `json:"metricType"`
		MetricUnit        *string                          `json:"metricUnit"`
		Subjects          *[]string                        `json:"subjects"`
		Visibility        *string                          `json:"visibility"`
		IndicatorOptions  map[string]chore.IndicatorOption `json:"indicatorOptions"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// For PATCH, name may be empty (no change); validate only if provided.
	if req.Name != "" || req.Icon != "" || req.Color != "" || req.Category != "" || req.IndicatorLabels != nil || req.IndicatorDefaults != nil {
		nameForVal := req.Name
		if nameForVal == "" {
			nameForVal = "x"
		}
		if code, msg := validateChoreInput(nameForVal, req.Icon, req.Color, req.Category, req.IndicatorLabels, req.IndicatorDefaults); code != 0 {
			writeError(w, code, msg)
			return
		}
	}
	mt, mu := "", ""
	if req.MetricType != nil {
		mt = *req.MetricType
	}
	if req.MetricUnit != nil {
		mu = *req.MetricUnit
	}
	if code, msg := validateMetric(mt, mu); code != 0 {
		writeError(w, code, msg)
		return
	}
	if req.Subjects != nil {
		if code, msg := validateSubjects(*req.Subjects); code != 0 {
			writeError(w, code, msg)
			return
		}
	}
	if req.Visibility != nil && !chore.ValidVisibility(*req.Visibility) {
		writeError(w, http.StatusBadRequest, "invalid visibility")
		return
	}
	if req.IndicatorOptions != nil {
		labels := req.IndicatorLabels
		if labels == nil {
			existing, err := h.service.GetVisible(r.Context(), user.ID, *user.HouseholdID, id)
			if err != nil {
				writeError(w, http.StatusNotFound, "chore not found")
				return
			}
			labels = existing.IndicatorLabels
		}
		if code, msg := validateIndicatorOptions(req.IndicatorOptions, labels); code != 0 {
			writeError(w, code, msg)
			return
		}
	}

	// Capture old visibility for schedule-assignment cleanup on household→admins transition.
	var oldVis string
	if req.Visibility != nil {
		if existing, err := h.service.GetChore(r.Context(), id); err == nil {
			oldVis = existing.Visibility
			if oldVis == "" {
				oldVis = chore.VisibilityHousehold
			}
		}
	}

	updated, err := h.service.UpdateChoreWithOptions(r.Context(), id, *user.HouseholdID, req.Name, req.Icon, req.Color, req.Category, req.IndicatorLabels, req.IndicatorDefaults, req.FollowUpEnabled, req.MetricType, req.MetricUnit, req.Subjects, req.Visibility, user.ID, req.IndicatorOptions)
	if err != nil {
		if errors.Is(err, chore.ErrNotAdmin) {
			writeError(w, http.StatusForbidden, "admin access required")
			return
		}
		if err.Error() == "chore not found" || errors.Is(err, chore.ErrNotFound) {
			writeError(w, http.StatusNotFound, "chore not found")
			return
		}
		if strings.Contains(err.Error(), "invalid visibility") || strings.Contains(err.Error(), "invalid metric type") {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if errors.Is(err, household.ErrNotMember) {
			writeError(w, http.StatusForbidden, "admin access required")
			return
		}
		if errors.Is(err, chore.ErrDuplicateName) {
			writeError(w, http.StatusConflict, duplicateChoreName)
			return
		}
		writeServerError(w, "could not update activity", err)
		return
	}

	cleared := 0
	if req.Visibility != nil && oldVis == chore.VisibilityHousehold && updated.Visibility == chore.VisibilityAdmins && h.scheduleStore != nil && h.householdStore != nil {
		if schedules, err := h.scheduleStore.ListByHousehold(r.Context(), *user.HouseholdID); err == nil {
			for _, s := range schedules {
				if s.ChoreID != id || s.AssignedUserID == nil {
					continue
				}
				role, err := h.householdStore.GetMembershipForHousehold(r.Context(), *s.AssignedUserID, *user.HouseholdID)
				if err != nil {
					continue
				}
				if role != household.RoleOwner && role != household.RoleAdmin {
					// Clear member assignment
					s.AssignedUserID = nil
					if _, uerr := h.scheduleStore.Update(r.Context(), s); uerr == nil {
						cleared++
					}
				}
			}
		}
	}

	resp := map[string]any{"chore": updated, "status": "updated"}
	if cleared > 0 {
		resp["clearedAssignments"] = cleared
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *ChoreHandler) Delete(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.CurrentUser(r.Context())
	if !ok || user.HouseholdID == nil {
		writeError(w, http.StatusUnauthorized, "no household")
		return
	}

	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid chore id")
		return
	}

	if err := h.service.DeleteChoreForUser(r.Context(), id, *user.HouseholdID, user.ID); err != nil {
		if err.Error() == "chore not found" || errors.Is(err, chore.ErrNotFound) {
			writeError(w, http.StatusNotFound, "chore not found")
			return
		}
		writeError(w, http.StatusForbidden, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *ChoreHandler) Reorder(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.CurrentUser(r.Context())
	if user.HouseholdID == nil {
		writeError(w, http.StatusUnauthorized, "no household")
		return
	}

	var req struct {
		ChoreIDs []int64 `json:"choreIds"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Verify each chore is visible to the caller; a member must not be able to reorder a private task.
	for _, cid := range req.ChoreIDs {
		if _, err := h.service.GetVisible(r.Context(), user.ID, *user.HouseholdID, cid); err != nil {
			writeError(w, http.StatusNotFound, "chore not found")
			return
		}
	}

	if err := h.service.ReorderChores(r.Context(), *user.HouseholdID, req.ChoreIDs); err != nil {
		writeServerError(w, "failed to reorder chores", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "reordered"})
}

func (h *ChoreHandler) RestoreDefault(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.CurrentUser(r.Context())
	if !ok || user.HouseholdID == nil {
		writeError(w, http.StatusUnauthorized, "no household")
		return
	}

	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid chore id")
		return
	}

	restored, err := h.service.RestoreDefaultChoreForUser(r.Context(), id, *user.HouseholdID, user.ID)
	if err != nil {
		if err.Error() == "chore not found" || errors.Is(err, chore.ErrNotFound) {
			writeError(w, http.StatusNotFound, "chore not found")
			return
		}
		writeError(w, http.StatusForbidden, err.Error())
		return
	}

	// The iOS app shows the activity from this answer.
	writeJSON(w, http.StatusOK, map[string]any{"chore": restored, "status": "restored"})
}

func (h *ChoreHandler) GetDefaults(w http.ResponseWriter, r *http.Request) {
	defaults := h.service.GetSystemDefaults()
	writeJSON(w, http.StatusOK, map[string]any{"defaults": defaults})
}

// Packs lists the activity packs offered during setup and in Manage.
func (h *ChoreHandler) Packs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"packs": chore.Packs})
}

// AddPacks seeds activity packs into the current household, named for the
// baby and pets given, and answers with the activities it added.
func (h *ChoreHandler) AddPacks(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.CurrentUser(r.Context())
	if user.HouseholdID == nil {
		writeError(w, http.StatusUnauthorized, "no household")
		return
	}
	var req struct {
		Packs []chore.PackPick `json:"packs"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	added, err := h.service.AddPacks(r.Context(), *user.HouseholdID, req.Packs)
	var packErr *chore.PackError
	if errors.As(err, &packErr) {
		writeError(w, http.StatusBadRequest, packErr.Message)
		return
	}
	if err != nil {
		writeServerError(w, "failed to add activities", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": added})
}

func (h *ChoreHandler) SeedDefaults(w http.ResponseWriter, r *http.Request) {
	user, _ := middleware.CurrentUser(r.Context())
	if user.HouseholdID == nil {
		writeError(w, http.StatusUnauthorized, "no household")
		return
	}

	if err := h.service.SeedDefaultChores(r.Context(), *user.HouseholdID); err != nil {
		writeServerError(w, "failed to seed default chores", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "seeded"})
}
