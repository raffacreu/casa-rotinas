# 0003 — Backfill a task from its dtstart on first generation

**Status:** accepted
**Date:** 2026-11-30
**Milestone:** M1

## Context

The materialization window is `today - 7d .. today + 56d`, so a server that was
off for a week catches up on boot. But `M3-maintenance-health.md` requires a task
created with `dtstart` 400 days ago and `FREQ=MONTHLY;INTERVAL=6` to surface the
missed occurrences as overdue. With a fixed seven-day floor those rows would
never exist.

## Decision

When a task has no occurrences yet (first generation after create, or after an
edit that left it empty), expand from `dtstart` instead of `today - 7d`, capped
at the last 366 dates. Every later run keeps the normal window.

## Consequences

A task created with a past start date shows its real overdue history, and the
job stays cheap because the backfill happens once per task. Editing `dtstart`
later does not retroactively create history: past occurrences are immutable by
design (`SPEC.md` §5.1).
