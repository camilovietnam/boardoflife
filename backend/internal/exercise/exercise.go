// Package exercise implements the per-user exercise log: validation rules,
// the persistence port and the HTTP handlers.
package exercise

import (
	"context"
	"time"
)

// Exercise types.
const (
	TypeWeightTraining = "weight_training"
	TypeSwimming       = "swimming"
)

const (
	dateLayout  = "2006-01-02"
	monthLayout = "2006-01"

	minYear = 2000
	maxYear = 2100
)

// earliestDate is the oldest session date accepted (inclusive).
var earliestDate = time.Date(minYear, time.January, 1, 0, 0, 0, 0, time.UTC)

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
	d := Draft{Type: in.Type, Date: utcMidnight(now)}

	if !ValidType(in.Type) {
		errs["type"] = "must be one of weight_training, swimming"
	}

	if in.Date != nil {
		date, problem := parseDate(*in.Date, now)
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

// parseDate parses a strict YYYY-MM-DD calendar date and checks it lies in
// [2000-01-01, today(UTC)+1 day]. The extra day allows for users in time
// zones ahead of UTC. It returns what is wrong, or "".
func parseDate(raw string, now time.Time) (time.Time, string) {
	// time.Parse insists on two-digit month and day and a four-digit year
	// for this layout; the length check also rules out stray whitespace.
	date, err := time.Parse(dateLayout, raw)
	if err != nil || len(raw) != len(dateLayout) {
		return time.Time{}, "must be a valid date in YYYY-MM-DD format"
	}
	if date.Before(earliestDate) {
		return time.Time{}, "must not be before 2000-01-01"
	}
	if latest := utcMidnight(now).AddDate(0, 0, 1); date.After(latest) {
		return time.Time{}, "must not be later than tomorrow (UTC)"
	}
	return date, ""
}

// parseMonth parses a strict YYYY-MM month (years 2000 to 2100) and returns
// the half-open range [first day of the month, first day of the next).
func parseMonth(raw string) (from, to time.Time, problem string) {
	from, err := time.Parse(monthLayout, raw)
	if err != nil || len(raw) != len(monthLayout) || from.Year() < minYear || from.Year() > maxYear {
		return time.Time{}, time.Time{}, "is required and must be a month in YYYY-MM format between 2000-01 and 2100-12"
	}
	return from, from.AddDate(0, 1, 0), ""
}

func utcMidnight(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
