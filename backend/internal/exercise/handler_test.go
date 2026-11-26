package exercise

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"boardoflife/backend/internal/auth"
)

// today is the fixed server clock of the tests.
var today = time.Date(2026, time.June, 15, 23, 30, 0, 0, time.UTC)

// memStore is an in-memory Store for tests. A fake clock advances on every
// write so created_at is deterministic.
type memStore struct {
	nextID   int64
	clock    time.Time
	owner    map[int64]int64 // session id -> user id
	sessions map[int64]Session
}

func newMemStore() *memStore {
	return &memStore{
		clock:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		owner:    map[int64]int64{},
		sessions: map[int64]Session{},
	}
}

func (m *memStore) Create(_ context.Context, userID int64, d Draft) (Session, error) {
	m.nextID++
	m.clock = m.clock.Add(time.Minute)
	s := Session{ID: m.nextID, Type: d.Type, Date: d.Date.Format(dateLayout), CreatedAt: m.clock}
	m.sessions[s.ID], m.owner[s.ID] = s, userID
	return s, nil
}

func (m *memStore) ListRange(_ context.Context, userID int64, from, to time.Time) ([]Session, error) {
	items := []Session{}
	for id, s := range m.sessions {
		// Dates are YYYY-MM-DD strings, so lexical order is calendar order.
		if m.owner[id] == userID && s.Date >= from.Format(dateLayout) && s.Date < to.Format(dateLayout) {
			items = append(items, s)
		}
	}
	slices.SortFunc(items, func(a, b Session) int {
		if c := strings.Compare(a.Date, b.Date); c != 0 {
			return c
		}
		return int(a.ID - b.ID)
	})
	return items, nil
}

// award is one recorded HealthAwarder call.
type award struct {
	userID     int64
	section    string
	halfPoints int
}

// fakeHealth records awards; with err set it fails every call.
type fakeHealth struct {
	calls []award
	err   error
}

func (f *fakeHealth) Award(_ context.Context, userID int64, section string, halfPoints int) error {
	f.calls = append(f.calls, award{userID, section, halfPoints})
	return f.err
}

func testAPI() http.Handler { return testAPIWithHealth(&fakeHealth{}) }

// testAPIWithHealth wires the real handler to a fake authentication
// middleware that trusts the X-Test-User header (a user id); no header means
// anonymous.
func testAPIWithHealth(health HealthAwarder) http.Handler {
	fakeAuth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, err := strconv.ParseInt(r.Header.Get("X-Test-User"), 10, 64)
			if err != nil {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), auth.User{ID: id, Role: auth.RoleUser})))
		})
	}
	h := newHandler(newMemStore(), health, fakeAuth, func() time.Time { return today })
	r := chi.NewRouter()
	r.Route("/api", h.Routes)
	return r
}

func do(t *testing.T, api http.Handler, user, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != "" {
		req.Header.Set("X-Test-User", user)
	}
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

type validationBody struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields"`
}

func mustLog(t *testing.T, api http.Handler, user, typ, date string) Session {
	t.Helper()
	body := `{"type":"` + typ + `","date":"` + date + `"}`
	rec := do(t, api, user, http.MethodPost, "/api/exercise-sessions", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %s: %d %s", body, rec.Code, rec.Body)
	}
	return decode[Session](t, rec)
}

func month(t *testing.T, api http.Handler, user, m string) listResponse {
	t.Helper()
	rec := do(t, api, user, http.MethodGet, "/api/exercise-sessions?month="+m, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("month %s: %d %s", m, rec.Code, rec.Body)
	}
	return decode[listResponse](t, rec)
}

func dates(items []Session) []string {
	out := []string{}
	for _, s := range items {
		out = append(out, s.Date)
	}
	return out
}

func TestRequiresAuthentication(t *testing.T) {
	api := testAPI()
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/exercise-sessions?month=2026-03"},
		{http.MethodPost, "/api/exercise-sessions"},
	} {
		rec := do(t, api, "", tc.method, tc.path, `{"type":"swimming"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d", tc.method, tc.path, rec.Code)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s: missing no-store", tc.method, tc.path)
		}
	}
}

func TestCreateBothTypes(t *testing.T) {
	api := testAPI()
	for _, typ := range []string{TypeWeightTraining, TypeSwimming} {
		rec := do(t, api, "1", http.MethodPost, "/api/exercise-sessions",
			`{"type":"`+typ+`","date":"2026-03-10"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", typ, rec.Code, rec.Body)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Error("missing no-store")
		}
		s := decode[Session](t, rec)
		if s.ID == 0 || s.Type != typ || s.Date != "2026-03-10" || s.CreatedAt.IsZero() {
			t.Fatalf("session = %+v", s)
		}
	}
}

func TestCreateDefaultsToUTCToday(t *testing.T) {
	api := testAPI()
	for _, body := range []string{`{"type":"swimming"}`, `{"type":"swimming","date":null}`} {
		rec := do(t, api, "1", http.MethodPost, "/api/exercise-sessions", body)
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
		}
		if got := decode[Session](t, rec).Date; got != "2026-06-15" {
			t.Errorf("%s: date = %q, want 2026-06-15", body, got)
		}
	}
}

func TestCreateDateBounds(t *testing.T) {
	api := testAPI()
	// Today + 1 day and 2000-01-01 are the inclusive limits.
	mustLog(t, api, "1", TypeSwimming, "2026-06-16")
	mustLog(t, api, "1", TypeSwimming, "2000-01-01")
	mustLog(t, api, "1", TypeSwimming, "2024-02-29")
}

func TestCreateValidationErrors(t *testing.T) {
	api := testAPI()
	for _, tc := range []struct {
		name, body string
		code       int
		field      string
	}{
		{"missing type", `{"date":"2026-03-10"}`, 400, "type"},
		{"empty type", `{"type":""}`, 400, "type"},
		{"unknown type", `{"type":"running"}`, 400, "type"},
		{"wrong case type", `{"type":"Swimming"}`, 400, "type"},
		{"impossible date", `{"type":"swimming","date":"2026-02-30"}`, 400, "date"},
		{"not a leap year", `{"type":"swimming","date":"2025-02-29"}`, 400, "date"},
		{"month 13", `{"type":"swimming","date":"2026-13-01"}`, 400, "date"},
		{"no zero padding", `{"type":"swimming","date":"2026-2-3"}`, 400, "date"},
		{"wrong separator", `{"type":"swimming","date":"2026/03/10"}`, 400, "date"},
		{"timestamp", `{"type":"swimming","date":"2026-03-10T10:00:00Z"}`, 400, "date"},
		{"padded", `{"type":"swimming","date":" 2026-03-10"}`, 400, "date"},
		{"empty date", `{"type":"swimming","date":""}`, 400, "date"},
		{"far future", `{"type":"swimming","date":"2099-01-01"}`, 400, "date"},
		{"day after tomorrow", `{"type":"swimming","date":"2026-06-17"}`, 400, "date"},
		{"before 2000", `{"type":"swimming","date":"1999-12-31"}`, 400, "date"},
		{"both invalid", `{"type":"x","date":"y"}`, 400, "type"},
		{"unknown field", `{"type":"swimming","id":9}`, 400, ""},
		{"user_id field", `{"type":"swimming","user_id":2}`, 400, ""},
		{"date not a string", `{"type":"swimming","date":20260310}`, 400, ""},
		{"malformed json", `{"type":`, 400, ""},
		{"too large", `{"type":"` + strings.Repeat("x", 2<<10) + `"}`, 413, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, api, "1", http.MethodPost, "/api/exercise-sessions", tc.body)
			if rec.Code != tc.code {
				t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
			}
			body := decode[validationBody](t, rec)
			if body.Error == "" {
				t.Error("missing error message")
			}
			if tc.field != "" && body.Fields[tc.field] == "" {
				t.Errorf("fields = %v, want %q", body.Fields, tc.field)
			}
		})
	}

	// Rejected requests store nothing.
	if got := month(t, api, "1", "2026-03"); len(got.Items) != 0 {
		t.Errorf("rejected requests created sessions: %+v", got.Items)
	}
}

func TestListMonthBoundaries(t *testing.T) {
	api := testAPI()
	for _, d := range []string{
		"2026-02-28", "2026-03-01", "2026-03-15", "2026-03-31", "2026-04-01",
	} {
		mustLog(t, api, "1", TypeSwimming, d)
	}

	got := month(t, api, "1", "2026-03")
	if got.Month != "2026-03" {
		t.Errorf("month = %q", got.Month)
	}
	if want := []string{"2026-03-01", "2026-03-15", "2026-03-31"}; !slices.Equal(dates(got.Items), want) {
		t.Errorf("March = %v, want %v", dates(got.Items), want)
	}
	if want := []string{"2026-02-28"}; !slices.Equal(dates(month(t, api, "1", "2026-02").Items), want) {
		t.Errorf("February must only hold the 28th")
	}
	if want := []string{"2026-04-01"}; !slices.Equal(dates(month(t, api, "1", "2026-04").Items), want) {
		t.Errorf("April must only hold the 1st")
	}
}

func TestListDecemberRollover(t *testing.T) {
	api := testAPI()
	for _, d := range []string{"2025-12-31", "2026-01-01"} {
		mustLog(t, api, "1", TypeWeightTraining, d)
	}
	if got := dates(month(t, api, "1", "2025-12").Items); !slices.Equal(got, []string{"2025-12-31"}) {
		t.Errorf("December = %v", got)
	}
	if got := dates(month(t, api, "1", "2026-01").Items); !slices.Equal(got, []string{"2026-01-01"}) {
		t.Errorf("January = %v", got)
	}
}

func TestListLeapDay(t *testing.T) {
	api := testAPI()
	for _, d := range []string{"2024-02-29", "2024-03-01"} {
		mustLog(t, api, "1", TypeSwimming, d)
	}
	if got := dates(month(t, api, "1", "2024-02").Items); !slices.Equal(got, []string{"2024-02-29"}) {
		t.Errorf("leap February = %v", got)
	}
	if got := month(t, api, "1", "2025-02"); len(got.Items) != 0 {
		t.Errorf("non-leap February = %v", dates(got.Items))
	}
}

func TestListOrderAndMultiplePerDay(t *testing.T) {
	api := testAPI()
	// Created out of calendar order; same-day sessions keep insertion (id) order.
	c := mustLog(t, api, "1", TypeSwimming, "2026-03-12")
	a := mustLog(t, api, "1", TypeWeightTraining, "2026-03-05")
	b := mustLog(t, api, "1", TypeSwimming, "2026-03-05")
	d := mustLog(t, api, "1", TypeSwimming, "2026-03-05")

	got := month(t, api, "1", "2026-03").Items
	ids := []int64{}
	for _, s := range got {
		ids = append(ids, s.ID)
	}
	if want := []int64{a.ID, b.ID, d.ID, c.ID}; !slices.Equal(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	if got[0].Type != TypeWeightTraining || got[1].Type != TypeSwimming {
		t.Errorf("types = %s, %s", got[0].Type, got[1].Type)
	}
}

func TestListEmptyMonthIsAnArray(t *testing.T) {
	rec := do(t, testAPI(), "1", http.MethodGet, "/api/exercise-sessions?month=2026-03", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("missing no-store")
	}
	if want := `{"month":"2026-03","items":[]}`; strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("body = %s, want %s", rec.Body, want)
	}
}

func TestListMonthValidation(t *testing.T) {
	api := testAPI()
	for _, query := range []string{
		"",
		"?month=",
		"?month=2026-13",
		"?month=2026-00",
		"?month=2026-3",
		"?month=26-03",
		"?month=2026",
		"?month=2026-03-01",
		"?month=1999-12",
		"?month=2101-01",
		"?month=march",
		"?month=%202026-03",
	} {
		rec := do(t, api, "1", http.MethodGet, "/api/exercise-sessions"+query, "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%q = %d, want 400", query, rec.Code)
			continue
		}
		if decode[validationBody](t, rec).Fields["month"] == "" {
			t.Errorf("%q: no field error for month: %s", query, rec.Body)
		}
	}

	for _, ok := range []string{"2000-01", "2100-12"} {
		if rec := do(t, api, "1", http.MethodGet, "/api/exercise-sessions?month="+ok, ""); rec.Code != http.StatusOK {
			t.Errorf("%s = %d, want 200", ok, rec.Code)
		}
	}
}

func TestOwnershipIsolation(t *testing.T) {
	api := testAPI()
	mustLog(t, api, "1", TypeSwimming, "2026-03-10")
	mustLog(t, api, "2", TypeWeightTraining, "2026-03-10")

	for user, want := range map[string]string{"1": TypeSwimming, "2": TypeWeightTraining} {
		items := month(t, api, user, "2026-03").Items
		if len(items) != 1 || items[0].Type != want {
			t.Errorf("user %s sees %+v, want only a %s session", user, items, want)
		}
	}
	if got := month(t, api, "3", "2026-03"); len(got.Items) != 0 {
		t.Errorf("user 3 sees other users' sessions: %+v", got.Items)
	}
}
