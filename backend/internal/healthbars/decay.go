package healthbars

import (
	"context"
	"log/slog"
	"time"
)

// DecaySteps is the number of whole timeouts contained in elapsed: the
// points a bar loses. It is 0 for a non-positive elapsed time or timeout.
func DecaySteps(elapsed, timeout time.Duration) int {
	if elapsed <= 0 || timeout <= 0 {
		return 0
	}
	return int(elapsed / timeout)
}

// Decayed applies the decay rules to r as of now and reports whether it
// changed. A bar loses one half-point per full timeout since LastUpdated,
// never below zero, and LastUpdated advances by exactly that many timeouts
// (not to now), so the decay phase is preserved: a bar last touched 47h ago
// loses a point now and the next one an hour later (timeout 24h).
//
// Bars already at zero are left alone: there is nothing to take away, and
// any later activity resets LastUpdated anyway, so no backlog can build up.
//
// The SQLStore implements the same rules in a single UPDATE.
func Decayed(r Record, now time.Time, timeout time.Duration) (Record, bool) {
	steps := DecaySteps(now.Sub(r.LastUpdated), timeout)
	if steps == 0 || r.HalfPoints == 0 {
		return r, false
	}
	return Record{
		HalfPoints:  max(0, r.HalfPoints-steps),
		LastUpdated: r.LastUpdated.Add(time.Duration(steps) * timeout),
	}, true
}

// Decayer applies the periodic decay; Store implements it.
type Decayer interface {
	Decay(ctx context.Context, now time.Time, timeout time.Duration) (int, error)
}

// RunDecay decays all health bars once immediately and then every interval
// until ctx is cancelled. It blocks, so run it in its own goroutine. After
// downtime the first run applies the whole catch-up decay at once.
func RunDecay(ctx context.Context, d Decayer, interval, timeout time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		decayOnce(ctx, d, timeout)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func decayOnce(ctx context.Context, d Decayer, timeout time.Duration) {
	n, err := d.Decay(ctx, time.Now(), timeout)
	switch {
	case ctx.Err() != nil: // shutting down; the error is just the cancellation.
	case err != nil:
		slog.Error("health bar decay", "err", err)
	case n > 0:
		slog.Info("health bar decay", "bars", n)
	}
}
