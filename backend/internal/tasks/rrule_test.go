package tasks

import (
	"errors"
	"testing"
	"time"
)

func mustLoc(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	return loc
}

func date(t *testing.T, loc *time.Location, value string) time.Time {
	t.Helper()
	d, err := time.ParseInLocation(time.DateOnly, value, loc)
	if err != nil {
		t.Fatalf("parse date %q: %v", value, err)
	}
	return d
}

func TestValidateAcceptsSupportedRules(t *testing.T) {
	loc := mustLoc(t)
	start := date(t, loc, "2026-11-30")

	cases := []string{
		"FREQ=DAILY",
		"FREQ=DAILY;INTERVAL=3",
		"FREQ=WEEKLY;BYDAY=TU,TH",
		"FREQ=WEEKLY;INTERVAL=2;BYDAY=MO",
		"FREQ=MONTHLY;BYMONTHDAY=1",
		"FREQ=MONTHLY;INTERVAL=6",
		"FREQ=YEARLY",
		"FREQ=WEEKLY;BYDAY=MO;COUNT=10",
		"FREQ=DAILY;UNTIL=20271231",
		"RRULE:FREQ=WEEKLY;BYDAY=MO",
	}

	for _, body := range cases {
		if err := Validate(body, start, loc); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", body, err)
		}
	}
}

func TestValidateRejectsInvalidRules(t *testing.T) {
	loc := mustLoc(t)
	start := date(t, loc, "2026-11-30")

	cases := []struct {
		name string
		body string
		want error
	}{
		{"empty", "   ", ErrEmptyRule},
		{"no freq", "INTERVAL=2", ErrInvalidRule},
		{"garbage", "FREQ=WHENEVER", ErrInvalidRule},
		{"bad interval", "FREQ=WEEKLY;INTERVAL=zero", ErrInvalidRule},
		{"hourly", "FREQ=HOURLY", ErrSubDaily},
		{"minutely", "FREQ=MINUTELY", ErrSubDaily},
		{"secondly", "FREQ=SECONDLY", ErrSubDaily},
		{"time of day", "FREQ=DAILY;BYHOUR=8", ErrUnsupportedTime},
		{"minutes", "FREQ=DAILY;BYMINUTE=30", ErrUnsupportedTime},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.body, start, loc)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Validate(%q) = %v, want %v", tc.body, err, tc.want)
			}
		})
	}
}

func TestValidateRejectsExplodingRule(t *testing.T) {
	loc := mustLoc(t)
	start := date(t, loc, "2026-11-30")

	// The public cap is a backstop: with sub-daily frequencies and time-of-day
	// parts already rejected, a rule cannot exceed 366 dates a year. Exercise the
	// guard with a lower cap so the rejection path stays covered.
	err := validateWithin("FREQ=WEEKLY;BYDAY=MO", start, loc, 3)
	if !errors.Is(err, ErrTooManyOccurrences) {
		t.Fatalf("validateWithin = %v, want ErrTooManyOccurrences", err)
	}

	// Daily forever is exactly 365/366 a year: allowed by the yearly cap.
	if err := Validate("FREQ=DAILY", start, loc); err != nil {
		t.Fatalf("daily forever must be accepted, got %v", err)
	}
}

func TestExpandWeeklyOnMonday(t *testing.T) {
	loc := mustLoc(t)
	start := date(t, loc, "2026-11-30") // a Monday

	rule, err := Parse("FREQ=WEEKLY;BYDAY=MO", start, loc)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	got := Expand(rule, start, date(t, loc, "2026-12-28"), loc)

	want := []string{"2026-11-30", "2026-12-07", "2026-12-14", "2026-12-21", "2026-12-28"}
	if len(got) != len(want) {
		t.Fatalf("Expand returned %d dates, want %d: %v", len(got), len(want), got)
	}
	for i, d := range got {
		if formatted := d.Format(time.DateOnly); formatted != want[i] {
			t.Errorf("date[%d] = %s, want %s", i, formatted, want[i])
		}
		if d.Hour() != 0 || d.Minute() != 0 || d.Location() != loc {
			t.Errorf("date[%d] = %v, want midnight in %s", i, d, loc)
		}
	}
}

func TestExpandRespectsUntil(t *testing.T) {
	loc := mustLoc(t)
	start := date(t, loc, "2026-11-30")

	rule, err := Parse("FREQ=WEEKLY;BYDAY=MO;UNTIL=20261214", start, loc)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	got := Expand(rule, start, date(t, loc, "2027-01-31"), loc)
	if len(got) != 3 {
		t.Fatalf("Expand returned %d dates, want 3: %v", len(got), got)
	}
	if last := got[len(got)-1].Format(time.DateOnly); last != "2026-12-14" {
		t.Fatalf("last occurrence = %s, want 2026-12-14", last)
	}
}

func TestExpandCollapsesDuplicateDates(t *testing.T) {
	loc := mustLoc(t)
	start := date(t, loc, "2026-11-30")

	// BYDAY with a repeated weekday must still yield one occurrence per date.
	rule, err := Parse("FREQ=WEEKLY;BYDAY=MO,MO", start, loc)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	got := Expand(rule, start, date(t, loc, "2026-12-07"), loc)
	if len(got) != 2 {
		t.Fatalf("Expand returned %d dates, want 2: %v", len(got), got)
	}
}

func TestParseAnchorsAtDtstartInHouseholdTimezone(t *testing.T) {
	loc := mustLoc(t)
	// A date column arrives as midnight UTC; the rule must still anchor on the
	// same calendar day in the household timezone.
	start := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

	rule, err := Parse("FREQ=DAILY;COUNT=2", start, loc)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	got := Expand(rule, start, date(t, loc, "2026-12-31"), loc)
	if len(got) != 2 {
		t.Fatalf("Expand returned %d dates, want 2: %v", len(got), got)
	}
	if first := got[0].Format(time.DateOnly); first != "2026-11-30" {
		t.Fatalf("first occurrence = %s, want 2026-11-30", first)
	}
}
