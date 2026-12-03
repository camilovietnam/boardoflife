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

func TestAdjustNegativeClampsAtZeroAndKeepsLastUpdated(t *testing.T) {
	st := newMemStore()
	ctx := context.Background()
	st.bars[barKey{1, "mindfulness"}] = Record{HalfPoints: 3, LastUpdated: t0}
	svc := NewService(st)

	if err := svc.Adjust(ctx, 1, "mindfulness", -2); err != nil {
		t.Fatal(err)
	}
	if got := st.bars[barKey{1, "mindfulness"}]; got.HalfPoints != 1 || !got.LastUpdated.Equal(t0) {
		t.Fatalf("bar = %+v, want 1 half-point and untouched last_updated", got)
	}
	if err := svc.Adjust(ctx, 1, "mindfulness", -2); err != nil {
		t.Fatal(err)
	}
	if got := st.bars[barKey{1, "mindfulness"}]; got.HalfPoints != 0 || !got.LastUpdated.Equal(t0) {
		t.Fatalf("bar = %+v, want clamped at 0 and untouched last_updated", got)
	}
}

func TestAdjustPositiveResetsLastUpdated(t *testing.T) {
	st := newMemStore()
	stale := st.clock.Add(-time.Hour)
	st.bars[barKey{1, "mindfulness"}] = Record{HalfPoints: 5, LastUpdated: stale}
	if err := NewService(st).Adjust(context.Background(), 1, "mindfulness", 2); err != nil {
		t.Fatal(err)
	}
	if got := st.bars[barKey{1, "mindfulness"}]; got.HalfPoints != 7 || !got.LastUpdated.After(stale) {
		t.Fatalf("bar = %+v", got)
	}
}

func TestAdjustOnMissingBarStartsAtDefaultThenAppliesDelta(t *testing.T) {
	for _, tc := range []struct{ delta, want int }{{2, 12}, {-2, 8}, {-100, 0}, {100, maxHalfPoints}} {
		st := newMemStore()
		if err := NewService(st).Adjust(context.Background(), 1, "mindfulness", tc.delta); err != nil {
			t.Fatal(err)
		}
		if got := st.bars[barKey{1, "mindfulness"}].HalfPoints; got != tc.want {
			t.Errorf("delta %d on missing bar: health = %d, want %d", tc.delta, got, tc.want)
		}
	}
}

func TestAdjustRejectsBadInput(t *testing.T) {
	svc := NewService(newMemStore())
	if err := svc.Adjust(context.Background(), 1, "nonsense", 1); err == nil {
		t.Error("unknown section accepted")
	}
	if err := svc.Adjust(context.Background(), 1, "books", 0); err == nil {
		t.Error("zero delta accepted")
	}
}
