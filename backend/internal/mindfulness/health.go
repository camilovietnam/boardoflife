package mindfulness

import (
	"context"
	"log/slog"
)

// Health bar effects, in half-points (1 = 0.5 on the visible bar).
const (
	healthSection = "mindfulness"

	rewardPositive  = 2  // +1.0: a positive event
	penaltyNegative = -2 // -1.0: a negative event
)

// HealthAdjuster changes a health bar. healthbars.Service implements it; the
// interface lives here to keep the packages decoupled. A positive change
// resets the bar's decay clock, a negative one does not.
type HealthAdjuster interface {
	Adjust(ctx context.Context, userID int64, section string, halfPoints int) error
}

// healthDelta is the effect of an event of the given kind on the bar.
func healthDelta(kind string) int {
	if kind == KindNegative {
		return penaltyNegative
	}
	return rewardPositive
}

// adjust is best-effort: a failure is logged (ids only) and never fails the
// request.
func (h *Handler) adjust(ctx context.Context, userID int64, s Session) {
	if err := h.health.Adjust(ctx, userID, healthSection, healthDelta(s.Kind)); err != nil {
		slog.Warn("adjust health failed", "user_id", userID, "section", healthSection, "session_id", s.ID, "err", err)
	}
}
