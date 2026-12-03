// Package exercise implements the per-user exercise log: validation rules,
// the persistence port and the HTTP handlers.
package exercise

import (
	"context"
	"time"

	"boardoflife/backend/internal/calendar"
)

// Exercise types.
const (
	TypeWeightTraining = "weight_training"
	TypeSwimming       = "swimming"
)

const dateLayout = calendar.DateLayout

// Session is a logged exercise session as exposed over the API.
type Session struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
	// Date is the calendar day (YYYY-MM-DD) the user did the session, in
	// their own local time. It is not derived from CreatedAt.
	Date      string    `json:"date"`
	CreatedAt time.Time `json:"created_at"`
}

// Draft is a validated session ready to be stored. Date is midnight UTC of
// the calendar day; only its year, month and day are meaningful.
type Draft struct {
	Type string
	Date time.Time
}

// Store is the persistence port of the exercise package. Every method is
// scoped to userID: another user's sessions behave as if they did not exist.
type Store interface {
	Create(ctx context.Context, userID int64, d Draft) (Session, error)
	// ListRange returns the user's sessions with from <= date < to, ordered
	// by date and then id, both ascending. It never returns a nil slice.
	ListRange(ctx context.Context, userID int64, from, to time.Time) ([]Session, error)
}

// ValidType reports whether t is a known exercise type.
func ValidType(t string) bool {
	return t == TypeWeightTraining || t == TypeSwimming
}

// FieldErrors maps a JSON field (or query parameter) name to a human
// readable problem.
type FieldErrors map[string]string

func (e FieldErrors) Error() string { return "validation failed" }

// Input is the body of POST /exercise-sessions.
type Input struct {
	Type string  `json:"type"`
	Date *string `json:"date"`
}

// Validate checks the input against now (the server clock) and returns the
// Draft to store. A missing date means today in UTC. On failure the returned
// error is a non-empty FieldErrors.
func (in Input) Validate(now time.Time) (Draft, error) {
	errs := FieldErrors{}
	d := Draft{Type: in.Type, Date: calendar.UTCMidnight(now)}

	if !ValidType(in.Type) {
		errs["type"] = "must be one of weight_training, swimming"
	}

	if in.Date != nil {
		date, problem := calendar.ParseDate(*in.Date, now)
		if problem != "" {
			errs["date"] = problem
		} else {
			d.Date = date
		}
	}

	if len(errs) > 0 {
		return Draft{}, errs
	}
	return d, nil
}
