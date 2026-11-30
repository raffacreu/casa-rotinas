// Package tasks owns the task template and its recurrence rules.
package tasks

import (
	"errors"
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

// MaxOccurrencesPerYear bounds how many occurrences a rule may produce in its
// first twelve months. It keeps daily routines valid while rejecting rules that
// would explode the materialization job. See docs/decisions/0002-rrule-limits.md.
const MaxOccurrencesPerYear = 366

// Validation failures. Messages are user-facing (pt-BR) and always land on the
// `rrule` field (AGENTS.md R11).
var (
	ErrEmptyRule          = errors.New("informe a recorrência")
	ErrInvalidRule        = errors.New("recorrência inválida")
	ErrSubDaily           = errors.New("a frequência mínima é diária")
	ErrUnsupportedTime    = errors.New("hora do dia não é suportada na recorrência")
	ErrTooManyOccurrences = errors.New("a recorrência gera ocorrências demais (máximo de 366 por ano)")
)

// DateOnly returns the calendar date of t (read in t's own location, which is
// how a `date` column comes back from Postgres) at midnight in loc.
func DateOnly(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

// Parse turns an RRULE body (without the `RRULE:` prefix) into a rule anchored
// at dtstart, evaluated in the household timezone.
func Parse(body string, dtstart time.Time, loc *time.Location) (*rrule.RRule, error) {
	body = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body), "RRULE:"))
	if body == "" {
		return nil, ErrEmptyRule
	}

	opt, err := rrule.StrToROptionInLocation(body, loc)
	if err != nil {
		return nil, ErrInvalidRule
	}

	switch opt.Freq {
	case rrule.SECONDLY, rrule.MINUTELY, rrule.HOURLY:
		return nil, ErrSubDaily
	}

	// Time of day lives in tasks.due_time, not in the recurrence. Allowing it
	// here would put several occurrences on the same calendar date.
	if len(opt.Byhour) > 0 || len(opt.Byminute) > 0 || len(opt.Bysecond) > 0 {
		return nil, ErrUnsupportedTime
	}

	opt.Dtstart = DateOnly(dtstart, loc)

	rule, err := rrule.NewRRule(*opt)
	if err != nil {
		return nil, ErrInvalidRule
	}
	return rule, nil
}

// Validate parses body and rejects rules that yield too many occurrences in the
// first year after dtstart.
func Validate(body string, dtstart time.Time, loc *time.Location) error {
	return validateWithin(body, dtstart, loc, MaxOccurrencesPerYear)
}

// validateWithin is Validate with an explicit cap, so the guard itself stays
// testable even though the public cap is unreachable while sub-daily rules and
// BYHOUR/BYMINUTE/BYSECOND are rejected.
func validateWithin(body string, dtstart time.Time, loc *time.Location, limit int) error {
	rule, err := Parse(body, dtstart, loc)
	if err != nil {
		return err
	}

	start := DateOnly(dtstart, loc)
	if len(rule.Between(start, start.AddDate(1, 0, 0), true)) > limit {
		return ErrTooManyOccurrences
	}
	return nil
}

// Expand returns the occurrence dates of rule between from and to, both
// inclusive, as midnight values in loc. Duplicated calendar dates collapse into
// one entry.
func Expand(rule *rrule.RRule, from, to time.Time, loc *time.Location) []time.Time {
	raw := rule.Between(DateOnly(from, loc), DateOnly(to, loc), true)

	dates := make([]time.Time, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, t := range raw {
		d := DateOnly(t, loc)
		key := d.Format(time.DateOnly)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		dates = append(dates, d)
	}
	return dates
}
