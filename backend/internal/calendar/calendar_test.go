package calendar

import (
	"testing"
	"time"
)

var now = time.Date(2026, time.June, 15, 23, 30, 0, 0, time.UTC)

func TestParseDate(t *testing.T) {
	for _, tc := range []struct {
		raw string
		ok  bool
	}{
		{"2026-06-15", true},
		{"2026-06-16", true}, // UTC today + 1 day is the inclusive limit
		{"2000-01-01", true},
		{"2024-02-29", true},
		{"2026-06-17", false},
		{"1999-12-31", false},
		{"2025-02-29", false},
		{"2026-02-30", false},
		{"2026-2-3", false},
		{"2026/03/10", false},
		{" 2026-03-10", false},
		{"2026-03-10T10:00:00Z", false},
		{"", false},
	} {
		date, problem := ParseDate(tc.raw, now)
		if (problem == "") != tc.ok {
			t.Errorf("ParseDate(%q) problem = %q, want ok=%v", tc.raw, problem, tc.ok)
		}
		if tc.ok && date.Format(DateLayout) != tc.raw {
			t.Errorf("ParseDate(%q) = %v", tc.raw, date)
		}
	}
}

func TestParseMonth(t *testing.T) {
	from, to, problem := ParseMonth("2025-12")
	if problem != "" || from.Format(DateLayout) != "2025-12-01" || to.Format(DateLayout) != "2026-01-01" {
		t.Fatalf("ParseMonth(2025-12) = %v, %v, %q", from, to, problem)
	}
	for _, raw := range []string{"", "2026-13", "2026-00", "2026-3", "26-03", "2026", "2026-03-01", "1999-12", "2101-01", " 2026-03"} {
		if _, _, problem := ParseMonth(raw); problem == "" {
			t.Errorf("ParseMonth(%q) accepted", raw)
		}
	}
	for _, raw := range []string{"2000-01", "2100-12"} {
		if _, _, problem := ParseMonth(raw); problem != "" {
			t.Errorf("ParseMonth(%q) = %q", raw, problem)
		}
	}
}

func TestUTCMidnight(t *testing.T) {
	local := time.Date(2026, time.June, 16, 1, 0, 0, 0, time.FixedZone("x", 2*3600)) // 2026-06-15 23:00 UTC
	if got := UTCMidnight(local).Format(DateLayout); got != "2026-06-15" {
		t.Fatalf("UTCMidnight = %s", got)
	}
}
