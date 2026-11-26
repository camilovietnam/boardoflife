package healthbars

import (
	"context"
	"testing"
	"time"
)

func TestAwardAddsAndCapsAtFullHealth(t *testing.T) {
	st := newMemStore()
	svc := NewService(st)
	ctx := context.Background()
	st.bars[barKey{1, "books"}] = Record{HalfPoints: 10, LastUpdated: t0}

	if err := svc.Award(ctx, 1, "books", 4); err != nil {
		t.Fatal(err)
	}
	if got := st.bars[barKey{1, "books"}].HalfPoints; got != 14 {
		t.Fatalf("health = %d half-points, want 14", got)
	}
	if err := svc.Award(ctx, 1, "books", 100); err != nil {
		t.Fatal(err)
	}
	if got := st.bars[barKey{1, "books"}].HalfPoints; got != maxHalfPoints {
		t.Fatalf("health = %d, want capped at %d", got, maxHalfPoints)
	}
}

func TestAwardOnMissingBarStartsAtDefaultThenAppliesGain(t *testing.T) {
	for _, tc := range []struct{ gain, want int }{
		{1, 11},
		{4, 14}, // not 4 (gain alone) and not 20 (full health)
		{10, maxHalfPoints},
		{100, maxHalfPoints}, // capped
	} {
		st := newMemStore()
		if err := NewService(st).Award(context.Background(), 1, "exercise", tc.gain); err != nil {
			t.Fatal(err)
		}
		if got := st.bars[barKey{1, "exercise"}].HalfPoints; got != tc.want {
			t.Errorf("gain %d on missing bar: health = %d, want %d", tc.gain, got, tc.want)
		}
	}
}

// Activity resets the decay clock even when the cap swallows the gain.
func TestAwardResetsLastUpdatedEvenWhenCapped(t *testing.T) {
	st := newMemStore()
	stale := st.clock.Add(-time.Hour)
	st.bars[barKey{1, "books"}] = Record{HalfPoints: maxHalfPoints, LastUpdated: stale}
	if err := NewService(st).Award(context.Background(), 1, "books", 2); err != nil {
		t.Fatal(err)
	}
	if got := st.bars[barKey{1, "books"}]; got.HalfPoints != maxHalfPoints || !got.LastUpdated.After(stale) {
		t.Fatalf("bar = %+v, want full health and a fresh last_updated", got)
	}
}

func TestAwardIsolatedPerUserAndSection(t *testing.T) {
	st := newMemStore()
	st.bars[barKey{1, "books"}] = Record{HalfPoints: 4, LastUpdated: t0}
	st.bars[barKey{2, "books"}] = Record{HalfPoints: 4, LastUpdated: t0}
	st.bars[barKey{1, "exercise"}] = Record{HalfPoints: 4, LastUpdated: t0}
	if err := NewService(st).Award(context.Background(), 1, "books", 2); err != nil {
		t.Fatal(err)
	}
	if st.bars[barKey{2, "books"}].HalfPoints != 4 || st.bars[barKey{1, "exercise"}].HalfPoints != 4 {
		t.Fatal("award leaked into another user or section")
	}
}

func TestAwardRejectsBadInput(t *testing.T) {
	svc := NewService(newMemStore())
	for _, tc := range []struct {
		section string
		half    int
	}{{"nonsense", 1}, {"books", 0}, {"books", -2}} {
		if err := svc.Award(context.Background(), 1, tc.section, tc.half); err == nil {
			t.Errorf("Award(%q, %d) = nil, want error", tc.section, tc.half)
		}
	}
}
