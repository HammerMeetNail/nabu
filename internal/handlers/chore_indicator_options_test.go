package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/HammerMeetNail/nabu/internal/chore"
)

func choreRequest(t *testing.T, h *ChoreHandler, method, id, body string, sessionID string, authed func(*http.Request) *http.Request) (int, chore.Chore, string) {
	t.Helper()
	req := authed(httptest.NewRequest(method, "/api/chores/"+id, strings.NewReader(body)))
	req.Header.Set("Content-Type", "application/json")
	if id != "" {
		req.SetPathValue("id", id)
	}
	rec := httptest.NewRecorder()
	if method == http.MethodPost {
		h.Create(rec, req)
	} else {
		h.Update(rec, req)
	}
	var out struct {
		Chore chore.Chore `json:"chore"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out.Chore, rec.Body.String()
}

func TestChoreIndicatorOptions(t *testing.T) {
	handler, sessionID, authService, _ := setupChoreTest(t)
	authed := func(r *http.Request) *http.Request { return withUser(r, authService, sessionID) }

	code, created, body := choreRequest(t, handler, http.MethodPost, "", `{
		"name":"Feed Baby","icon":"🍼","color":"#EC4899","metricType":"amount","metricUnit":"mL",
		"indicatorLabels":["🍼 formula","🤱 breast","🥣 solids","🍪 snack"],
		"indicatorDefaults":["🍼 formula","🤱 breast"],
		"indicatorOptions":{"🤱 breast":{"hidden":true},"🥣 solids":{"unit":" bites "},"🍪 snack":{"noAmount":true},"🍼 formula":{"unit":"OZ"}}
	}`, sessionID, authed)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	want := map[string]chore.IndicatorOption{
		"🤱 breast": {Hidden: true}, "🥣 solids": {Unit: "bites"}, "🍪 snack": {NoAmount: true},
	}
	if len(created.IndicatorOptions) != len(want) {
		t.Fatalf("options = %+v", created.IndicatorOptions)
	}
	for label, opt := range want {
		if !reflect.DeepEqual(created.IndicatorOptions[label], opt) {
			t.Fatalf("%s = %+v, want %+v", label, created.IndicatorOptions[label], opt)
		}
	}
	// A hidden type is never preselected.
	if len(created.IndicatorDefaults) != 1 || created.IndicatorDefaults[0] != "🍼 formula" {
		t.Fatalf("defaults = %v", created.IndicatorDefaults)
	}
	id := strconv.FormatInt(created.ID, 10)

	// An update that leaves the options out keeps them, less any for a label it
	// removes.
	code, updated, body := choreRequest(t, handler, http.MethodPatch, id, `{"indicatorLabels":["🍼 formula","🤱 breast","🥣 solids"]}`, sessionID, authed)
	if code != http.StatusOK {
		t.Fatalf("labels: %d %s", code, body)
	}
	if !updated.IndicatorOptions["🤱 breast"].Hidden || updated.IndicatorOptions["🥣 solids"].Unit != "bites" {
		t.Fatalf("options lost: %+v", updated.IndicatorOptions)
	}
	if _, ok := updated.IndicatorOptions["🍪 snack"]; ok {
		t.Fatalf("removed label kept its options: %+v", updated.IndicatorOptions)
	}

	// Showing breast again: options are replaced as a whole.
	code, updated, body = choreRequest(t, handler, http.MethodPatch, id, `{"indicatorOptions":{"🥣 solids":{"unit":"g"}}}`, sessionID, authed)
	if code != http.StatusOK || updated.IndicatorOptions["🤱 breast"].Hidden || updated.IndicatorOptions["🥣 solids"].Unit != "g" {
		t.Fatalf("replace: %d %+v %s", code, updated.IndicatorOptions, body)
	}

	// A type's choices are trimmed and repeats dropped, in their order.
	code, updated, body = choreRequest(t, handler, http.MethodPatch, id, `{"indicatorOptions":{"🥣 solids":{"unit":"bites","choices":[" banana ","avocado","Banana","oatmeal"]}}}`, sessionID, authed)
	if code != http.StatusOK || !reflect.DeepEqual(updated.IndicatorOptions["🥣 solids"].Choices, []string{"banana", "avocado", "oatmeal"}) {
		t.Fatalf("choices: %d %+v %s", code, updated.IndicatorOptions, body)
	}
	// Choices alone are a setting.
	code, updated, body = choreRequest(t, handler, http.MethodPatch, id, `{"indicatorOptions":{"🥣 solids":{"choices":["pear"]}}}`, sessionID, authed)
	if code != http.StatusOK || !reflect.DeepEqual(updated.IndicatorOptions["🥣 solids"], chore.IndicatorOption{Choices: []string{"pear"}}) {
		t.Fatalf("choices alone: %d %+v %s", code, updated.IndicatorOptions, body)
	}

	// An activity without an amount keeps only "hidden".
	code, updated, body = choreRequest(t, handler, http.MethodPatch, id, `{"metricType":"none","indicatorOptions":{"🥣 solids":{"unit":"g","hidden":true,"choices":["pear"]}}}`, sessionID, authed)
	if code != http.StatusOK || !reflect.DeepEqual(updated.IndicatorOptions["🥣 solids"], chore.IndicatorOption{Hidden: true}) {
		t.Fatalf("no metric: %d %+v %s", code, updated.IndicatorOptions, body)
	}

	for name, req := range map[string]string{
		"unknown label":      `{"indicatorOptions":{"🍌 banana":{"hidden":true}}}`,
		"unit and no amount": `{"indicatorOptions":{"🥣 solids":{"unit":"g","noAmount":true}}}`,
		"long unit":          `{"indicatorOptions":{"🥣 solids":{"unit":"thirteen-char"}}}`,
		"control unit":       `{"indicatorOptions":{"🥣 solids":{"unit":"g\u0000"}}}`,
		"label not sent":     `{"indicatorLabels":["🍼 formula"],"indicatorOptions":{"🥣 solids":{"hidden":true}}}`,
		"empty choice":       `{"indicatorOptions":{"🥣 solids":{"choices":["pear","  "]}}}`,
		"long choice":        `{"indicatorOptions":{"🥣 solids":{"choices":["` + strings.Repeat("a", 31) + `"]}}}`,
		"control choice":     `{"indicatorOptions":{"🥣 solids":{"choices":["pe\u0000ar"]}}}`,
		"too many choices":   `{"indicatorOptions":{"🥣 solids":{"choices":[` + strings.Repeat(`"x",`, 30) + `"y"]}}}`,
	} {
		if code, _, body := choreRequest(t, handler, http.MethodPatch, id, req, sessionID, authed); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	if code, _, body := choreRequest(t, handler, http.MethodPost, "", `{"name":"Bad","indicatorLabels":["a"],"indicatorOptions":{"b":{"hidden":true}}}`, sessionID, authed); code != http.StatusBadRequest {
		t.Errorf("create with unknown label: %d %s", code, body)
	}
}

func TestChoreIndicatorOptionsStayInTheirHousehold(t *testing.T) {
	handler, sessionID, authService, householdService := setupChoreTest(t)
	authed := func(r *http.Request) *http.Request { return withUser(r, authService, sessionID) }
	code, created, body := choreRequest(t, handler, http.MethodPost, "", `{"name":"Feed","indicatorLabels":["a","b"]}`, sessionID, authed)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	bob, bobSession := quickRegister(authService, "bob@example.com")
	if _, err := householdService.CreateHousehold(context.Background(), "Bob's", "", bob.ID); err != nil {
		t.Fatal(err)
	}
	bobAuthed := func(r *http.Request) *http.Request { return withUser(r, authService, bobSession.ID) }
	id := strconv.FormatInt(created.ID, 10)
	if code, _, body := choreRequest(t, handler, http.MethodPatch, id, `{"indicatorOptions":{"a":{"hidden":true}}}`, bobSession.ID, bobAuthed); code != http.StatusNotFound {
		t.Fatalf("other household: %d %s", code, body)
	}
	got, err := handler.service.GetChore(context.Background(), created.ID)
	if err != nil || len(got.IndicatorOptions) != 0 {
		t.Fatalf("options changed: %+v %v", got.IndicatorOptions, err)
	}
}

func TestRestoreDefaultClearsIndicatorOptions(t *testing.T) {
	ctx := context.Background()
	svc := chore.NewService(chore.NewMemoryStore())
	if err := svc.SeedDefaultChores(ctx, 1); err != nil {
		t.Fatal(err)
	}
	chores, err := svc.ListChores(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	var feed chore.Chore
	for _, c := range chores {
		if c.Name == "Feed Baby" {
			feed = c
		}
	}
	if _, err := svc.UpdateChoreWithOptions(ctx, feed.ID, 1, "", "", "", "", nil, nil, nil, nil, nil, nil, nil, 0, map[string]chore.IndicatorOption{"🤱 breast": {Hidden: true}}); err != nil {
		t.Fatal(err)
	}
	restored, err := svc.RestoreDefaultChoreForUser(ctx, feed.ID, 1, 0)
	if err != nil || len(restored.IndicatorOptions) != 0 {
		t.Fatalf("restore: %+v %v", restored.IndicatorOptions, err)
	}
	b, _ := json.Marshal(restored)
	if !strings.Contains(string(b), `"indicatorOptions":{}`) {
		t.Fatalf("json = %s", b)
	}
}
