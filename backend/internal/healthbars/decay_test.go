package healthbars

import (
	"context"
	"errors"
	"testing"
	"time"
)

const day = 24 * time.Hour

var t0 = time.Date(2025, 3, 1, 12, 0, 0, 0, time.UTC)

func TestDecaySteps(t *testing.T) {
	for _, tc := range []struct {
		name            string
		elapsed, timout time.Duration
		want            int
	}{
		{"just under", day - time.Nanosecond, day, 0},
		{"exactly at", day, day, 1},
		{"just over", day + time.Second, day, 1},
		{"47h", 47 * time.Hour, day, 1},
		{"2.5x", 60 * time.Hour, day, 2},
		{"negative elapsed (clock skew)", -time.Hour, day, 0},
		{"zero timeout is inert", day, 0, 0},
	} {
		if got := DecaySteps(tc.elapsed, tc.timout); got != tc.want {
			t.Errorf("%s: DecaySteps = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestDecayed(t *testing.T) {
	for _, tc := range []struct {
		name        string
		half        int
		age         time.Duration
		wantHalf    int
		wantAdvance time.Duration // how far LastUpdated moves; 0 = untouched
	}{
		{"just under timeout", 20, day - time.Second, 20, 0},
		{"exactly at timeout", 20, day, 19, day},
		{"2.5x loses two and keeps the phase", 20, 60 * time.Hour, 18, 2 * day},
		{"47h loses one, phase kept", 20, 47 * time.Hour, 19, day},
		{"clamped at zero, last_updated still advances by whole steps", 2, 5 * day, 0, 5 * day},
		{"already zero is left alone", 0, 5 * day, 0, 0},
		{"fresh bar", 20, 0, 20, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := Record{HalfPoints: tc.half, LastUpdated: t0}
			got, changed := Decayed(rec, t0.Add(tc.age), day)
			if got.HalfPoints != tc.wantHalf || !got.LastUpdated.Equal(t0.Add(tc.wantAdvance)) {
				t.Fatalf("got %+v, want half=%d advance=%v", got, tc.wantHalf, tc.wantAdvance)
			}
			if changed != (tc.wantAdvance != 0) {
				t.Errorf("changed = %v", changed)
			}
		})
	}
}

// The phase is preserved: after the first decay the next point comes exactly
// one timeout after the previous boundary, not one timeout after "now".
func TestDecayedNextPointArrivesOnPhase(t *testing.T) {
	rec := Record{HalfPoints: 20, LastUpdated: t0}
	rec, _ = Decayed(rec, t0.Add(47*time.Hour), day)
	if _, changed := Decayed(rec, t0.Add(47*time.Hour+59*time.Minute), day); changed {
		t.Fatal("must not decay before the next boundary")
	}
	rec, changed := Decayed(rec, t0.Add(48*time.Hour), day)
	if !changed || rec.HalfPoints != 18 {
		t.Fatalf("rec = %+v changed=%v, want 18 at 48h", rec, changed)
	}
}

func TestMemStoreDecayCountsOnlyChangedBars(t *testing.T) {
	st := newMemStore()
	ctx := context.Background()
	old := barKey{1, "books"}
	st.bars[old] = Record{HalfPoints: 20, LastUpdated: t0.Add(-2 * day)}
	st.bars[barKey{1, "exercise"}] = Record{HalfPoints: 20, LastUpdated: t0.Add(-time.Hour)}
	st.bars[barKey{2, "books"}] = Record{HalfPoints: 0, LastUpdated: t0.Add(-9 * day)}

	n, err := st.Decay(ctx, t0, day)
	if err != nil || n != 1 {
		t.Fatalf("affected = %d, err = %v, want 1", n, err)
	}
	if st.bars[old].HalfPoints != 18 {
		t.Errorf("old bar = %+v", st.bars[old])
	}
}

type fakeDecayer struct {
	calls   chan time.Duration
	err     error
	timeout time.Duration
}

func (f *fakeDecayer) Decay(_ context.Context, _ time.Time, timeout time.Duration) (int, error) {
	f.calls <- timeout
	return 1, f.err
}

func TestRunDecayRunsAtStartupThenOnTickUntilCancelled(t *testing.T) {
	d := &fakeDecayer{calls: make(chan time.Duration, 100), err: errors.New("boom")} // errors must not stop the loop
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { RunDecay(ctx, d, 5*time.Millisecond, 42*time.Minute); close(done) }()

	for range 3 { // startup run + at least two ticks
		select {
		case got := <-d.calls:
			if got != 42*time.Minute {
				t.Fatalf("timeout = %v", got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("decay did not run")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunDecay did not stop after cancel")
	}
}
