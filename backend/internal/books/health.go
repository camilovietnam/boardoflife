package books

import (
	"context"
	"log/slog"
)

// Health bar rewards, in half-points (1 = 0.5 on the visible bar).
const (
	healthSection = "books"

	rewardNewBook  = 1 // +0.5: adding a book
	rewardProgress = 2 // +1.0: moving a book forward
	rewardFinish   = 4 // +2.0: reaching 100% (replaces the progress reward)
)

// HealthAwarder rewards user activity on a health bar. healthbars.Service
// implements it; the interface lives here to keep the packages decoupled.
type HealthAwarder interface {
	Award(ctx context.Context, userID int64, section string, halfPoints int) error
}

// progressReward is the reward for a PUT that moved a book from previous to
// next progress (both already normalized). Finishing replaces, and does not
// add to, the plain progress reward; no forward movement earns nothing.
func progressReward(previous, next int) int {
	switch {
	case next >= 100 && previous < 100:
		return rewardFinish
	case next > previous:
		return rewardProgress
	default:
		return 0
	}
}

// award is best-effort: a failure is logged and never fails the request.
func (h *Handler) award(ctx context.Context, userID int64, halfPoints int) {
	if halfPoints == 0 {
		return
	}
	if err := h.health.Award(ctx, userID, healthSection, halfPoints); err != nil {
		slog.Warn("award health failed", "user_id", userID, "section", healthSection, "err", err)
	}
}
