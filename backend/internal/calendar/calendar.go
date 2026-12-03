// Package calendar holds the calendar-day rules shared by every log that is
// keyed by the day the USER says something happened (exercise sessions,
// mindfulness sessions): strict date and month parsing and the accepted range.
package calendar

import "time"

const (
	// DateLayout is the only accepted date format: YYYY-MM-DD.
	DateLayout = "2006-01-02"
	// MonthLayout is the only accepted month format: YYYY-MM.
	MonthLayout = "2006-01"

	minYear = 2000
	maxYear = 2100
)

// earliestDate is the oldest date accepted (inclusive).
var earliestDate = time.Date(minYear, time.January, 1, 0, 0, 0, 0, time.UTC)

// ParseDate parses a strict YYYY-MM-DD calendar date and checks it lies in
// [2000-01-01, today(UTC)+1 day]. The extra day allows for users in time
// zones ahead of UTC. It returns what is wrong, or "".
func ParseDate(raw string, now time.Time) (time.Time, string) {
	// time.Parse insists on two-digit month and day and a four-digit year
	// for this layout; the length check also rules out stray whitespace.
	date, err := time.Parse(DateLayout, raw)
	if err != nil || len(raw) != len(DateLayout) {
		return time.Time{}, "must be a valid date in YYYY-MM-DD format"
	}
	if date.Before(earliestDate) {
		return time.Time{}, "must not be before 2000-01-01"
	}
	if latest := UTCMidnight(now).AddDate(0, 0, 1); date.After(latest) {
		return time.Time{}, "must not be later than tomorrow (UTC)"
	}
	return date, ""
}

// ParseMonth parses a strict YYYY-MM month (years 2000 to 2100) and returns
// the half-open range [first day of the month, first day of the next).
func ParseMonth(raw string) (from, to time.Time, problem string) {
	from, err := time.Parse(MonthLayout, raw)
	if err != nil || len(raw) != len(MonthLayout) || from.Year() < minYear || from.Year() > maxYear {
		return time.Time{}, time.Time{}, "is required and must be a month in YYYY-MM format between 2000-01 and 2100-12"
	}
	return from, from.AddDate(0, 1, 0), ""
}

// UTCMidnight truncates t to the start of its UTC calendar day.
func UTCMidnight(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
