package healthbars

import (
	"context"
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
	if !ValidSection(section) {
		return fmt.Errorf("award health: unknown section %q", section)
	}
	if halfPoints <= 0 {
		return fmt.Errorf("award health: %d half-points is not a gain", halfPoints)
	}
	_, err := s.store.AddHealth(ctx, userID, section, halfPoints)
	return err
}
