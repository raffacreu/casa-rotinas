# 0002 — RRULE expansion limit is per year, not per two years

**Status:** accepted
**Date:** 2026-11-30
**Milestone:** M1

## Context

`SPEC.md` §5.3 and `M1-tasks.md` ask the backend to reject rules yielding more
than 366 occurrences in a two-year window. A daily routine yields ~731 in two
years, so the literal rule would reject "todo dia", a preset the same brief
requires. Sub-daily frequencies and `BYHOUR`/`BYMINUTE`/`BYSECOND` are already
rejected, so no accepted rule can exceed one occurrence per calendar day.

## Decision

Cap expansion at 366 occurrences in the first twelve months after `dtstart`.
Reject sub-daily frequencies and any time-of-day part; keep the yearly count as a
backstop against duplicate-yielding rules and future library changes.

## Consequences

Daily routines work forever. The cap is unreachable with today's accepted rules,
so it is covered by a unit test on the parameterised guard rather than through
the public API. A future frequency with more than one occurrence per day needs a
new decision, not a bigger cap.
