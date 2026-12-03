package mindfulness

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"boardoflife/backend/internal/healthbars"
)

func idOf(t *testing.T, env testEnv, user, name string) int64 {
	t.Helper()
	return typeNamed(t, env.api, user, name).ID
}

func TestPositiveSessionAdjustsPlusTwo(t *testing.T) {
	health := &fakeHealth{}
	env := newEnv(health)
	mustLog(t, env.api, "7", idOf(t, env, "7", "Meditation"), "2026-06-15")
	if want := []adjustment{{7, "mindfulness", 2}}; !slices.Equal(health.calls, want) {
		t.Fatalf("calls = %+v, want %+v", health.calls, want)
	}
}

func TestNegativeSessionAdjustsMinusTwo(t *testing.T) {
	health := &fakeHealth{}
	env := newEnv(health)
	mustLog(t, env.api, "7", idOf(t, env, "7", "Fit of anger"), "2026-06-15")
	if want := []adjustment{{7, "mindfulness", -2}}; !slices.Equal(health.calls, want) {
		t.Fatalf("calls = %+v, want %+v", health.calls, want)
	}
}

func TestEditedKindDecidesTheEffect(t *testing.T) {
	health := &fakeHealth{}
	env := newEnv(health)
	ty := typeNamed(t, env.api, "7", "Socializing")
	// Unused, so its kind may change; sessions then follow the new kind.
	put(t, env.api, "7", ty.ID, `{"name":"Socializing","kind":"negative","icon":"people"}`)
	mustLog(t, env.api, "7", ty.ID, "2026-06-15")
	if want := []adjustment{{7, "mindfulness", -2}}; !slices.Equal(health.calls, want) {
		t.Fatalf("calls = %+v, want %+v", health.calls, want)
	}
}

func TestBackfilledDatesAdjustToo(t *testing.T) {
	health := &fakeHealth{}
	env := newEnv(health)
	id := idOf(t, env, "7", "Meditation")
	mustLog(t, env.api, "7", id, "2000-01-01")
	mustLog(t, env.api, "7", id, "2026-06-16")
	if len(health.calls) != 2 {
		t.Fatalf("calls = %+v", health.calls)
	}
}

func TestNothingElseAdjustsHealth(t *testing.T) {
	health := &fakeHealth{}
	env := newEnv(health)
	meditation := idOf(t, env, "7", "Meditation")
	foreign := idOf(t, env, "8", "Meditation")
	id := strconv.FormatInt(meditation, 10)

	// Rejected session creates: 400 (validation, unknown, foreign type), 401, 413.
	for _, body := range []string{
		`{"type_id":99999}`,
		`{"type_id":` + strconv.FormatInt(foreign, 10) + `}`,
		`{"type_id":` + id + `,"date":"2026-02-30"}`,
		`{"type_id":` + id + `,"note":"` + strings.Repeat("x", 5<<10) + `"}`,
		`{"type_id":`,
	} {
		if rec := do(t, env.api, "7", http.MethodPost, sessionsPath, body); rec.Code < 400 {
			t.Errorf("%.40s = %d, want an error", body, rec.Code)
		}
	}
	if rec := do(t, env.api, "", http.MethodPost, sessionsPath, `{"type_id":`+id+`}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d", rec.Code)
	}

	// Type management and reads never touch the bar, including the 404/409s.
	mustLog(t, env.api, "7", meditation, "2026-03-10")
	health.calls = nil
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, typesPath, ""},
		{http.MethodPost, typesPath, `{"name":"Yoga","kind":"positive"}`},
		{http.MethodPost, typesPath, `{"name":"yoga","kind":"positive"}`},
		{http.MethodPut, typesPath + "/" + id, `{"name":"Meditation","kind":"negative"}`},
		{http.MethodPut, typesPath + "/999", `{"name":"X","kind":"negative"}`},
		{http.MethodDelete, typesPath + "/" + id, ""},
		{http.MethodDelete, typesPath + "/999", ""},
		{http.MethodGet, sessionsPath + "?month=2026-03", ""},
		{http.MethodGet, sessionsPath + "?month=bad", ""},
	} {
		do(t, env.api, "7", tc.method, tc.path, tc.body)
	}
	if len(health.calls) != 0 {
		t.Fatalf("calls = %+v, want none", health.calls)
	}
}

func TestAdjustFailureStillCreatesTheSession(t *testing.T) {
	health := &fakeHealth{err: errors.New("db down")}
	env := newEnv(health)
	s := mustLog(t, env.api, "7", idOf(t, env, "7", "Fit of anger"), "2026-03-10") // 201 or Fatal
	if len(health.calls) != 1 {
		t.Fatalf("calls = %+v, want one attempt", health.calls)
	}
	if got := month(t, env.api, "7", "2026-03").Items; len(got) != 1 || got[0].ID != s.ID {
		t.Fatalf("items = %+v, want the created session", got)
	}
}

// barStore is a minimal in-memory healthbars.Store that mirrors AddHealth in
// SQL (clamp to 0..20, default 10 for a missing bar, last_updated reset only
// by a positive delta), so the tests below run the real healthbars.Service.
type barStore struct {
	clock time.Time
	bars  map[int64]healthbars.Record // mindfulness bar per user
}

func newBarStore() *barStore {
	return &barStore{clock: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), bars: map[int64]healthbars.Record{}}
}

func (b *barStore) Get(context.Context, int64, string) (healthbars.Record, error) {
	return healthbars.Record{}, errors.New("unused")
}

func (b *barStore) Set(context.Context, int64, string, int) (healthbars.Record, error) {
	return healthbars.Record{}, errors.New("unused")
}

func (b *barStore) Decay(context.Context, time.Time, time.Duration) (int, error) { return 0, nil }

func (b *barStore) AddHealth(_ context.Context, userID int64, section string, delta int) (healthbars.Record, error) {
	if section != "mindfulness" {
		return healthbars.Record{}, errors.New("unexpected section " + section)
	}
	b.clock = b.clock.Add(time.Minute)
	rec, ok := b.bars[userID]
	if !ok {
		rec = healthbars.Record{HalfPoints: 10, LastUpdated: b.clock}
	}
	rec.HalfPoints = max(0, min(20, rec.HalfPoints+delta))
	if delta > 0 {
		rec.LastUpdated = b.clock
	}
	b.bars[userID] = rec
	return rec, nil
}

// bar runs the real healthbars.Service over a barStore and logs sessions
// through the real handler.
type realBar struct {
	env  testEnv
	bars *barStore
}

func newRealBar() realBar {
	bars := newBarStore()
	return realBar{env: newEnv(healthbars.NewService(bars)), bars: bars}
}

func (r realBar) log(t *testing.T, user, typeName string) {
	t.Helper()
	mustLog(t, r.env.api, user, idOf(t, r.env, user, typeName), "2026-03-10")
}

func TestHealthMatrixThroughRealService(t *testing.T) {
	for _, tc := range []struct {
		name      string
		start     int // half-points; -1 means no bar yet
		typeName  string
		want      int
		wantReset bool
	}{
		{"positive from the middle", 10, "Meditation", 12, true},
		{"negative from the middle", 10, "Fit of anger", 8, false},
		{"positive clamps at 20", 19, "Meditation", 20, true},
		{"positive at 20 stays and still resets the clock", 20, "Meditation", 20, true},
		{"negative clamps at 0", 1, "Fit of anger", 0, false},
		{"negative at 0 stays", 0, "Fit of anger", 0, false},
		{"missing bar: default 10, then +2", -1, "Meditation", 12, true},
		{"missing bar: default 10, then -2", -1, "Fit of anger", 8, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRealBar()
			stale := r.bars.clock.Add(-48 * time.Hour)
			if tc.start >= 0 {
				r.bars.bars[7] = healthbars.Record{HalfPoints: tc.start, LastUpdated: stale}
			}
			r.log(t, "7", tc.typeName)

			got := r.bars.bars[7]
			if got.HalfPoints != tc.want {
				t.Errorf("health = %d half-points, want %d", got.HalfPoints, tc.want)
			}
			if tc.start >= 0 {
				if reset := got.LastUpdated.After(stale); reset != tc.wantReset {
					t.Errorf("last_updated reset = %v, want %v (%v)", reset, tc.wantReset, got.LastUpdated)
				}
			}
		})
	}
}

func TestNegativeEventsDoNotPostponeDecay(t *testing.T) {
	r := newRealBar()
	stale := r.bars.clock.Add(-30 * time.Hour)
	r.bars.bars[7] = healthbars.Record{HalfPoints: 10, LastUpdated: stale}
	for range 3 {
		r.log(t, "7", "Fit of anger")
	}
	if got := r.bars.bars[7]; got.HalfPoints != 4 || !got.LastUpdated.Equal(stale) {
		t.Fatalf("bar = %+v, want 4 half-points and the original last_updated", got)
	}
	r.log(t, "7", "Meditation")
	if got := r.bars.bars[7]; got.HalfPoints != 6 || !got.LastUpdated.After(stale) {
		t.Fatalf("bar = %+v, want 6 half-points and a fresh last_updated", got)
	}
}

func TestHealthIsPerUser(t *testing.T) {
	r := newRealBar()
	r.bars.bars[8] = healthbars.Record{HalfPoints: 6, LastUpdated: r.bars.clock}
	r.log(t, "7", "Meditation")
	if r.bars.bars[8].HalfPoints != 6 {
		t.Fatal("user 8's bar changed")
	}
}
