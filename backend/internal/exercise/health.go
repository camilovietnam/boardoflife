package exercise

import (
	"context"
	"log/slog"
)

// Health bar reward, in half-points (1 = 0.5 on the visible bar).
const (
	healthSection = "exercise"

	rewardSession = 4 // +2.0: every logged session, whatever its date
)

// HealthAwarder rewards user activity on a health bar. healthbars.Service
// implements it; the interface lives here to keep the packages decoupled.
type HealthAwarder interface {
	Award(ctx context.Context, userID int64, section string, halfPoints int) error
}

// award is best-effort: a failure is logged and never fails the request.
func (h *Handler) award(ctx context.Context, userID int64) {
	if err := h.health.Award(ctx, userID, healthSection, rewardSession); err != nil {
		slog.Warn("award health failed", "user_id", userID, "section", healthSection, "err", err)
	}
}
