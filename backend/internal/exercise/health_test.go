package exercise

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"boardoflife/backend/internal/healthbars"
)

func postSession(t *testing.T, api http.Handler, user, body string) int {
	t.Helper()
	req := do(t, api, user, http.MethodPost, "/api/exercise-sessions", body)
	return req.Code
}

func TestCreateAwardsTwoPointsForBothTypes(t *testing.T) {
	for _, typ := range []string{TypeWeightTraining, TypeSwimming} {
		health := &fakeHealth{}
		api := testAPIWithHealth(health)
		mustLog(t, api, "7", typ, "2026-06-15")
		if want := []award{{7, "exercise", 4}}; !slices.Equal(health.calls, want) {
			t.Errorf("%s: awards = %+v, want %+v", typ, health.calls, want)
		}
	}
}

func TestCreateAwardsWithDefaultDate(t *testing.T) {
	health := &fakeHealth{}
	api := testAPIWithHealth(health)
	if code := postSession(t, api, "7", `{"type":"swimming"}`); code != http.StatusCreated {
		t.Fatalf("code = %d", code)
	}
	if len(health.calls) != 1 {
		t.Fatalf("awards = %+v, want one", health.calls)
	}
}

// Backfilled past days earn the same reward as today's session.
func TestCreateAwardsForExplicitPastDate(t *testing.T) {
	health := &fakeHealth{}
	api := testAPIWithHealth(health)
	mustLog(t, api, "7", TypeSwimming, "2024-02-29")
	mustLog(t, api, "7", TypeSwimming, "2000-01-01")
	if want := []award{{7, "exercise", 4}, {7, "exercise", 4}}; !slices.Equal(health.calls, want) {
		t.Fatalf("awards = %+v, want %+v", health.calls, want)
	}
}

func TestRejectedAndAnonymousRequestsAwardNothing(t *testing.T) {
	health := &fakeHealth{}
	api := testAPIWithHealth(health)
	for _, body := range []string{
		`{"type":"running"}`,
		`{"type":"swimming","date":"2026-02-30"}`,
		`{"type":"swimming","date":"2099-01-01"}`,
		`{"type":"swimming","user_id":2}`,
		`{"type":`,
	} {
		if code := postSession(t, api, "7", body); code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", body, code)
		}
	}
	if code := postSession(t, api, "", `{"type":"swimming"}`); code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d, want 401", code)
	}
	if len(health.calls) != 0 {
		t.Fatalf("awards = %+v, want none", health.calls)
	}
}

func TestListAwardsNothing(t *testing.T) {
	health := &fakeHealth{}
	api := testAPIWithHealth(health)
	month(t, api, "7", "2026-03")
	if len(health.calls) != 0 {
		t.Fatalf("awards = %+v, want none", health.calls)
	}
}

func TestAwardFailureDoesNotFailTheRequest(t *testing.T) {
	health := &fakeHealth{err: errors.New("db down")}
	api := testAPIWithHealth(health)
	s := mustLog(t, api, "7", TypeSwimming, "2026-03-10")
	if len(health.calls) != 1 {
		t.Fatalf("awards = %+v, want one attempt", health.calls)
	}
	// The session was still stored.
	if got := month(t, api, "7", "2026-03").Items; len(got) != 1 || got[0].ID != s.ID {
		t.Fatalf("items = %+v, want the created session", got)
	}
}

// barStore is a minimal in-memory healthbars.Store, so the tests below run
// the real healthbars.Service (cap, clock reset, per-user bars).
type barStore struct {
	clock time.Time
	bars  map[int64]healthbars.Record // exercise bar per user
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
	if section != "exercise" {
		return healthbars.Record{}, errors.New("unexpected section " + section)
	}
	b.clock = b.clock.Add(time.Minute)
	rec := b.bars[userID]
	rec = healthbars.Record{HalfPoints: min(20, rec.HalfPoints+delta), LastUpdated: b.clock}
	b.bars[userID] = rec
	return rec, nil
}

func TestAwardsAccumulateCapAndResetClockPerUser(t *testing.T) {
	bars := newBarStore()
	stale := bars.clock.Add(-time.Hour)
	bars.bars[7] = healthbars.Record{HalfPoints: 16, LastUpdated: stale}
	bars.bars[8] = healthbars.Record{HalfPoints: 6, LastUpdated: stale}
	api := testAPIWithHealth(healthbars.NewService(bars))

	mustLog(t, api, "7", TypeSwimming, "2026-03-10") // 16 + 4 = 20
	if got := bars.bars[7]; got.HalfPoints != 20 || !got.LastUpdated.After(stale) {
		t.Fatalf("user 7 bar = %+v, want 20 and a fresh last_updated", got)
	}

	fresh := bars.bars[7].LastUpdated
	mustLog(t, api, "7", TypeSwimming, "2026-03-11") // capped, clock still resets
	if got := bars.bars[7]; got.HalfPoints != 20 || !got.LastUpdated.After(fresh) {
		t.Fatalf("capped bar = %+v, want 20 and a newer last_updated", got)
	}

	if got := bars.bars[8]; got.HalfPoints != 6 || !got.LastUpdated.Equal(stale) {
		t.Fatalf("user 8 bar = %+v, want untouched", got)
	}
}
