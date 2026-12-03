package mindfulness

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const sessionsPath = "/api/mindfulness-sessions"

func TestCreateSessionShape(t *testing.T) {
	env := newEnv(&fakeHealth{})
	ty := typeNamed(t, env.api, "1", "Fit of anger")

	rec := do(t, env.api, "1", http.MethodPost, sessionsPath,
		`{"type_id":`+strconv.FormatInt(ty.ID, 10)+`,"date":"2026-03-10","note":"  traffic  "}`)
	if rec.Code != http.StatusCreated || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	s := decode[Session](t, rec)
	if s.ID == 0 || s.TypeID != ty.ID || s.TypeName != "Fit of anger" || s.Kind != KindNegative || s.Icon != "flame" ||
		s.Date != "2026-03-10" || s.Note == nil || *s.Note != "traffic" || s.CreatedAt.IsZero() {
		t.Fatalf("session = %+v", s)
	}
}

func TestCreateSessionDefaultsAndNullNote(t *testing.T) {
	env := newEnv(&fakeHealth{})
	ty := typeNamed(t, env.api, "1", "Meditation")
	id := strconv.FormatInt(ty.ID, 10)
	for _, body := range []string{
		`{"type_id":` + id + `}`,
		`{"type_id":` + id + `,"date":null,"note":null}`,
		`{"type_id":` + id + `,"note":""}`,
		`{"type_id":` + id + `,"note":"   \n "}`,
	} {
		rec := do(t, env.api, "1", http.MethodPost, sessionsPath, body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
		}
		s := decode[Session](t, rec)
		if s.Date != "2026-06-15" || s.Note != nil {
			t.Errorf("%s: date = %q note = %v, want UTC today and no note", body, s.Date, s.Note)
		}
		if !strings.Contains(rec.Body.String(), `"note":null`) {
			t.Errorf("%s: note must be an explicit null: %s", body, rec.Body)
		}
	}
}

func TestSessionNoteLength(t *testing.T) {
	env := newEnv(&fakeHealth{})
	id := strconv.FormatInt(typeNamed(t, env.api, "1", "Meditation").ID, 10)
	body := func(note string) string { return `{"type_id":` + id + `,"note":"` + note + `"}` }

	for _, ok := range []string{strings.Repeat("a", 500), strings.Repeat("é", 500), " " + strings.Repeat("a", 500) + " "} {
		if rec := do(t, env.api, "1", http.MethodPost, sessionsPath, body(ok)); rec.Code != http.StatusCreated {
			t.Errorf("%d characters = %d", len(ok), rec.Code)
		}
	}
	for _, bad := range []string{strings.Repeat("a", 501), strings.Repeat("é", 501)} {
		rec := do(t, env.api, "1", http.MethodPost, sessionsPath, body(bad))
		if rec.Code != http.StatusBadRequest || decode[errorBody](t, rec).Fields["note"] == "" {
			t.Errorf("%d bytes = %d %s", len(bad), rec.Code, rec.Body)
		}
	}
}

func TestSessionValidationMatrix(t *testing.T) {
	env := newEnv(&fakeHealth{})
	id := strconv.FormatInt(typeNamed(t, env.api, "1", "Meditation").ID, 10)
	other := typeNamed(t, env.api, "2", "Meditation")
	foreign := strconv.FormatInt(other.ID, 10)

	for _, tc := range []struct {
		name, body string
		code       int
		field      string
	}{
		{"missing type_id", `{"date":"2026-03-10"}`, 400, "type_id"},
		{"null type_id", `{"type_id":null}`, 400, "type_id"},
		{"unknown type", `{"type_id":99999}`, 400, "type_id"},
		{"zero type", `{"type_id":0}`, 400, "type_id"},
		{"negative type", `{"type_id":-3}`, 400, "type_id"},
		{"another user's type", `{"type_id":` + foreign + `}`, 400, "type_id"},
		{"type as string", `{"type_id":"1"}`, 400, ""},
		{"type as float", `{"type_id":1.5}`, 400, ""},
		{"impossible date", `{"type_id":` + id + `,"date":"2026-02-30"}`, 400, "date"},
		{"not a leap year", `{"type_id":` + id + `,"date":"2025-02-29"}`, 400, "date"},
		{"month 13", `{"type_id":` + id + `,"date":"2026-13-01"}`, 400, "date"},
		{"no zero padding", `{"type_id":` + id + `,"date":"2026-2-3"}`, 400, "date"},
		{"wrong separator", `{"type_id":` + id + `,"date":"2026/03/10"}`, 400, "date"},
		{"timestamp", `{"type_id":` + id + `,"date":"2026-03-10T10:00:00Z"}`, 400, "date"},
		{"padded", `{"type_id":` + id + `,"date":" 2026-03-10"}`, 400, "date"},
		{"empty date", `{"type_id":` + id + `,"date":""}`, 400, "date"},
		{"far future", `{"type_id":` + id + `,"date":"2099-01-01"}`, 400, "date"},
		{"day after tomorrow", `{"type_id":` + id + `,"date":"2026-06-17"}`, 400, "date"},
		{"before 2000", `{"type_id":` + id + `,"date":"1999-12-31"}`, 400, "date"},
		{"date and type", `{"type_id":99999,"date":"x"}`, 400, "date"},
		{"unknown field", `{"type_id":` + id + `,"user_id":2}`, 400, ""},
		{"malformed", `{"type_id":`, 400, ""},
		{"too large", `{"type_id":` + id + `,"note":"` + strings.Repeat("x", 5<<10) + `"}`, 413, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, env.api, "1", http.MethodPost, sessionsPath, tc.body)
			if rec.Code != tc.code {
				t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
			}
			body := decode[errorBody](t, rec)
			if body.Error == "" {
				t.Error("missing error message")
			}
			if tc.field != "" && body.Fields[tc.field] == "" {
				t.Errorf("fields = %v, want %q", body.Fields, tc.field)
			}
		})
	}
	if got := month(t, env.api, "1", "2026-03"); len(got.Items) != 0 || len(env.store.sessions) != 0 {
		t.Errorf("rejected requests stored sessions: %+v", env.store.sessions)
	}
}

func TestSessionDateBounds(t *testing.T) {
	env := newEnv(&fakeHealth{})
	id := typeNamed(t, env.api, "1", "Meditation").ID
	for _, d := range []string{"2026-06-16", "2000-01-01", "2024-02-29"} {
		mustLog(t, env.api, "1", id, d) // tomorrow (UTC) and 2000-01-01 are inclusive
	}
}

func TestListMonthBoundariesAndOrder(t *testing.T) {
	env := newEnv(&fakeHealth{})
	ty := typeNamed(t, env.api, "1", "Meditation").ID
	anger := typeNamed(t, env.api, "1", "Fit of anger").ID

	mustLog(t, env.api, "1", ty, "2026-02-28")
	late := mustLog(t, env.api, "1", ty, "2026-03-31")
	b := mustLog(t, env.api, "1", anger, "2026-03-05")
	first := mustLog(t, env.api, "1", ty, "2026-03-01")
	c := mustLog(t, env.api, "1", ty, "2026-03-05")
	mustLog(t, env.api, "1", ty, "2026-04-01")

	got := month(t, env.api, "1", "2026-03")
	if got.Month != "2026-03" {
		t.Errorf("month = %q", got.Month)
	}
	ids := []int64{}
	for _, s := range got.Items {
		ids = append(ids, s.ID)
	}
	// By date, then id: the two on the 5th keep insertion order.
	if want := []int64{first.ID, b.ID, c.ID, late.ID}; !slices.Equal(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	// Joined type fields.
	if got.Items[1].TypeName != "Fit of anger" || got.Items[1].Kind != KindNegative || got.Items[1].Icon != "flame" {
		t.Errorf("item = %+v", got.Items[1])
	}
	if n := len(month(t, env.api, "1", "2026-02").Items); n != 1 {
		t.Errorf("February = %d items", n)
	}
	if n := len(month(t, env.api, "1", "2026-04").Items); n != 1 {
		t.Errorf("April = %d items", n)
	}
}

func TestListEmptyMonthIsAnArray(t *testing.T) {
	env := newEnv(&fakeHealth{})
	rec := do(t, env.api, "1", http.MethodGet, sessionsPath+"?month=2026-03", "")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("code = %d", rec.Code)
	}
	if want := `{"month":"2026-03","items":[]}`; strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("body = %s, want %s", rec.Body, want)
	}
}

func TestListMonthValidation(t *testing.T) {
	env := newEnv(&fakeHealth{})
	for _, query := range []string{
		"", "?month=", "?month=2026-13", "?month=2026-00", "?month=2026-3", "?month=2026",
		"?month=2026-03-01", "?month=1999-12", "?month=2101-01", "?month=march", "?month=%202026-03",
	} {
		rec := do(t, env.api, "1", http.MethodGet, sessionsPath+query, "")
		if rec.Code != http.StatusBadRequest || decode[errorBody](t, rec).Fields["month"] == "" {
			t.Errorf("%q = %d %s", query, rec.Code, rec.Body)
		}
	}
	for _, ok := range []string{"2000-01", "2100-12"} {
		if rec := do(t, env.api, "1", http.MethodGet, sessionsPath+"?month="+ok, ""); rec.Code != http.StatusOK {
			t.Errorf("%s = %d", ok, rec.Code)
		}
	}
}

func TestSessionOwnershipIsolation(t *testing.T) {
	env := newEnv(&fakeHealth{})
	mine := typeNamed(t, env.api, "1", "Meditation").ID
	theirs := typeNamed(t, env.api, "2", "Meditation").ID
	mustLog(t, env.api, "1", mine, "2026-03-10")
	mustLog(t, env.api, "2", theirs, "2026-03-10")

	for user, typeID := range map[string]int64{"1": mine, "2": theirs} {
		items := month(t, env.api, user, "2026-03").Items
		if len(items) != 1 || items[0].TypeID != typeID {
			t.Errorf("user %s sees %+v", user, items)
		}
	}
	if got := month(t, env.api, "3", "2026-03").Items; len(got) != 0 {
		t.Errorf("user 3 sees %+v", got)
	}
	// A session cannot be logged against another user's type.
	body := `{"type_id":` + strconv.FormatInt(theirs, 10) + `}`
	if rec := do(t, env.api, "1", http.MethodPost, sessionsPath, body); rec.Code != http.StatusBadRequest {
		t.Errorf("foreign type = %d", rec.Code)
	}
	// session_count only counts the user's own.
	if got := typeNamed(t, env.api, "2", "Meditation").SessionCount; got != 1 {
		t.Errorf("user 2 session_count = %d", got)
	}
}
