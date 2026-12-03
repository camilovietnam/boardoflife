package mindfulness

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"boardoflife/backend/internal/auth"
)

// today is the fixed server clock of the tests.
var today = time.Date(2026, time.June, 15, 23, 30, 0, 0, time.UTC)

type typeRow struct {
	userID int64
	Type
}

type sessionRow struct {
	userID  int64
	id      int64
	typeID  int64
	date    string
	note    *string
	created time.Time
}

// memStore is an in-memory Store for tests that mirrors the semantics of
// SQLStore: per-user scoping, case-insensitive unique names, the type cap,
// the seeded marker and RESTRICT on types with sessions. A mutex stands in
// for the database's isolation.
type memStore struct {
	mu       sync.Mutex
	nextType int64
	nextSess int64
	clock    time.Time
	seeded   map[int64]bool
	types    []*typeRow
	sessions []*sessionRow
	seedRuns int // how many SeedDefaults calls actually inserted defaults
}

func newMemStore() *memStore {
	return &memStore{clock: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), seeded: map[int64]bool{}}
}

func (m *memStore) tick() time.Time {
	m.clock = m.clock.Add(time.Minute)
	return m.clock
}

func (m *memStore) find(userID, id int64) *typeRow {
	for _, t := range m.types {
		if t.userID == userID && t.ID == id {
			return t
		}
	}
	return nil
}

func (m *memStore) countSessions(typeID int64) int {
	n := 0
	for _, s := range m.sessions {
		if s.typeID == typeID {
			n++
		}
	}
	return n
}

func (m *memStore) nameTaken(userID, exceptID int64, name string) bool {
	for _, t := range m.types {
		if t.userID == userID && t.ID != exceptID && strings.EqualFold(t.Name, name) {
			return true
		}
	}
	return false
}

func (m *memStore) insertType(userID int64, d TypeDraft) Type {
	m.nextType++
	t := &typeRow{userID: userID, Type: Type{ID: m.nextType, Name: d.Name, Kind: d.Kind, Icon: d.Icon, CreatedAt: m.tick()}}
	m.types = append(m.types, t)
	return t.Type
}

func (m *memStore) SeedDefaults(_ context.Context, userID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seeded[userID] {
		return nil
	}
	m.seeded[userID] = true
	m.seedRuns++
	for _, d := range DefaultTypes {
		if !m.nameTaken(userID, 0, d.Name) {
			m.insertType(userID, d)
		}
	}
	return nil
}

func (m *memStore) ListTypes(_ context.Context, userID int64) ([]Type, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := []Type{}
	for _, t := range m.types {
		if t.userID == userID {
			t.SessionCount = m.countSessions(t.ID)
			items = append(items, t.Type)
		}
	}
	return items, nil
}

func (m *memStore) CreateType(_ context.Context, userID int64, d TypeDraft) (Type, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	owned := 0
	for _, t := range m.types {
		if t.userID == userID {
			owned++
		}
	}
	switch {
	case owned >= maxTypes:
		return Type{}, ErrTypeLimit
	case m.nameTaken(userID, 0, d.Name):
		return Type{}, ErrDuplicateName
	}
	return m.insertType(userID, d), nil
}

func (m *memStore) UpdateType(_ context.Context, userID, id int64, d TypeDraft) (Type, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.find(userID, id)
	switch {
	case t == nil:
		return Type{}, ErrNotFound
	case t.Kind != d.Kind && m.countSessions(id) > 0:
		return Type{}, &InUseError{SessionCount: m.countSessions(id)}
	case m.nameTaken(userID, id, d.Name):
		return Type{}, ErrDuplicateName
	}
	t.Name, t.Kind, t.Icon = d.Name, d.Kind, d.Icon
	t.SessionCount = m.countSessions(id)
	return t.Type, nil
}

func (m *memStore) DeleteType(_ context.Context, userID, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.find(userID, id)
	if t == nil {
		return ErrNotFound
	}
	if n := m.countSessions(id); n > 0 {
		return &InUseError{SessionCount: n}
	}
	m.types = slices.DeleteFunc(m.types, func(x *typeRow) bool { return x == t })
	return nil
}

func (m *memStore) view(s *sessionRow) Session {
	t := m.find(s.userID, s.typeID)
	return Session{ID: s.id, TypeID: s.typeID, TypeName: t.Name, Kind: t.Kind, Icon: t.Icon,
		Date: s.date, Note: s.note, CreatedAt: s.created}
}

func (m *memStore) CreateSession(_ context.Context, userID int64, d SessionDraft) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.find(userID, d.TypeID) == nil {
		return Session{}, ErrUnknownType
	}
	m.nextSess++
	s := &sessionRow{userID: userID, id: m.nextSess, typeID: d.TypeID, date: d.Date.Format(dateLayout), note: d.Note, created: m.tick()}
	m.sessions = append(m.sessions, s)
	return m.view(s), nil
}

func (m *memStore) ListSessions(_ context.Context, userID int64, from, to time.Time) ([]Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := []Session{}
	for _, s := range m.sessions {
		// Dates are YYYY-MM-DD strings, so lexical order is calendar order.
		if s.userID == userID && s.date >= from.Format(dateLayout) && s.date < to.Format(dateLayout) {
			items = append(items, m.view(s))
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

// adjustment is one recorded HealthAdjuster call.
type adjustment struct {
	userID     int64
	section    string
	halfPoints int
}

// fakeHealth records adjustments; with err set it fails every call.
type fakeHealth struct {
	calls []adjustment
	err   error
}

func (f *fakeHealth) Adjust(_ context.Context, userID int64, section string, halfPoints int) error {
	f.calls = append(f.calls, adjustment{userID, section, halfPoints})
	return f.err
}

// testEnv bundles the API with the store behind it.
type testEnv struct {
	api   http.Handler
	store *memStore
}

func newEnv(health HealthAdjuster) testEnv {
	store := newMemStore()
	return testEnv{api: apiFor(store, health), store: store}
}

// apiFor wires the real handler to a fake authentication middleware that
// trusts the X-Test-User header (a user id); no header means anonymous.
func apiFor(store Store, health HealthAdjuster) http.Handler {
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
	h := newHandler(store, health, fakeAuth, func() time.Time { return today })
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

// errorBody is the union of every error shape the API answers with.
type errorBody struct {
	Error        string            `json:"error"`
	Fields       map[string]string `json:"fields"`
	SessionCount *int              `json:"session_count"`
}

func listTypes(t *testing.T, api http.Handler, user string) []Type {
	t.Helper()
	rec := do(t, api, user, http.MethodGet, "/api/mindfulness-types", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list types: %d %s", rec.Code, rec.Body)
	}
	return decode[typeListResponse](t, rec).Items
}

func typeNamed(t *testing.T, api http.Handler, user, name string) Type {
	t.Helper()
	for _, ty := range listTypes(t, api, user) {
		if ty.Name == name {
			return ty
		}
	}
	t.Fatalf("user %s has no type %q", user, name)
	return Type{}
}

func mustCreateType(t *testing.T, api http.Handler, user, body string) Type {
	t.Helper()
	rec := do(t, api, user, http.MethodPost, "/api/mindfulness-types", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create type %s: %d %s", body, rec.Code, rec.Body)
	}
	return decode[Type](t, rec)
}

func mustLog(t *testing.T, api http.Handler, user string, typeID int64, date string) Session {
	t.Helper()
	body := `{"type_id":` + strconv.FormatInt(typeID, 10) + `,"date":"` + date + `"}`
	rec := do(t, api, user, http.MethodPost, "/api/mindfulness-sessions", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create session %s: %d %s", body, rec.Code, rec.Body)
	}
	return decode[Session](t, rec)
}

func month(t *testing.T, api http.Handler, user, m string) sessionListResponse {
	t.Helper()
	rec := do(t, api, user, http.MethodGet, "/api/mindfulness-sessions?month="+m, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("month %s: %d %s", m, rec.Code, rec.Body)
	}
	return decode[sessionListResponse](t, rec)
}

func TestRequiresAuthentication(t *testing.T) {
	env := newEnv(&fakeHealth{})
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/mindfulness-types"},
		{http.MethodPost, "/api/mindfulness-types"},
		{http.MethodPut, "/api/mindfulness-types/1"},
		{http.MethodDelete, "/api/mindfulness-types/1"},
		{http.MethodGet, "/api/mindfulness-sessions?month=2026-03"},
		{http.MethodPost, "/api/mindfulness-sessions"},
	} {
		rec := do(t, env.api, "", tc.method, tc.path, `{}`)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d", tc.method, tc.path, rec.Code)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s: missing no-store", tc.method, tc.path)
		}
	}
}

// decodeLoose decodes whatever it can of the body; it never fails, so one
// response can be inspected as either its success or its error shape.
func decodeLoose[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	return v
}
