package healthbars

import (
	"context"
	"errors"
	"fmt"
)

// Service lets other areas of the app reward activity.
type Service struct {
	store Store
}

func NewService(store Store) *Service { return &Service{store: store} }

// Award adds halfPoints (a positive number of half-points, i.e. 0.5 on the
// visible bar each) to the user's bar in section, capped at full health, and
// resets its decay clock.
func (s *Service) Award(ctx context.Context, userID int64, section string, halfPoints int) error {
	if halfPoints <= 0 {
		return fmt.Errorf("award health: %d half-points is not a gain", halfPoints)
	}
	return s.Adjust(ctx, userID, section, halfPoints)
}

// Adjust changes the user's bar in section by halfPoints, clamped to 0..20.
// A gain (positive) resets the decay clock; a loss (negative) does not, so a
// bad event never postpones the inactivity decay. Zero is rejected.
func (s *Service) Adjust(ctx context.Context, userID int64, section string, halfPoints int) error {
	if !ValidSection(section) {
		return fmt.Errorf("adjust health: unknown section %q", section)
	}
	if halfPoints == 0 {
		return errors.New("adjust health: a change of zero half-points")
	}
	_, err := s.store.AddHealth(ctx, userID, section, halfPoints)
	return err
}
