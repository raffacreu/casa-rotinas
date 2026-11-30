# M1 — Tasks, recurrence and Today

**Branch:** `feat/m1-tasks`
**Depends on:** M0 (auth, household, shell).
**Read first:** `AGENTS.md`, `SPEC.md` §5 (core model), §6 D1, §7, §9.

## Status

**Done** — 2026-11-30, branch `feat/m1-tasks`. `make check` green. Verified end to
end against the built binary: a weekly chore materialized 9 occurrences, a server
restart kept the count, and the Today screen completed a row with the optimistic
path in a real browser at 375px and 1280px.

Deliberate additions and findings, so later sessions are not surprised:

- **Yearly recurrence in the builder.** `FREQ=YEARLY` is valid for the backend
  (annual vaccines arrive in M3/M4), but without a preset `humanize()` leaked the
  raw rule and editing such a task silently dropped the recurrence. The builder
  now offers "Anual"; the brief's four presets are unchanged.
- **`tasks.due_time` exists and the API accepts/returns `"HH:MM"`**, but the M1
  form has no time field because the brief's form list omits it. The column is
  part of `SPEC.md` §7 and had to exist now.
- **Today rows are not a single tap target.** The checkbox completes and the
  title opens the task; a row containing a link cannot also be one button without
  breaking R16. Every target is at least 44px.
- **Overdue and upcoming rows show the due date.** A task with three missed
  occurrences produced three identical-looking rows; the date chip is what tells
  them apart.
- **`web/src/lib/dates.ts` was missing** and R13 requires it. "Today" always comes
  from `todayIn(household.timezone)`.
- **`server.Deps.Now`** injects the clock into task/occurrence handlers and the
  generator, so handler tests are deterministic instead of racing midnight.
- Decisions recorded: `docs/decisions/0002-rrule-limits.md` (yearly cap) and
  `docs/decisions/0003-occurrence-backfill.md` (backfill from `dtstart`).
- **Skip and reopen are reachable from the UI.** The brief's UI list only asks for
  completion, but `SPEC.md` §6 D1 wants "skipped (records why)". Pending rows on
  Today carry a "Pular" action that opens a native `<dialog>` asking for a reason;
  the history offers "Reabrir" while the 24h window is open. Both still validated
  by the API.
- **`make dev` now loads `.env`.** The M0 recipe never exported it, so the backend
  died with "DATABASE_URL is required" unless the shell had the variables already.
- Skipped maintenance occurrences still leave the overdue bucket in M1; M3 owns
  the category-aware rule (`TODO(M3)` in `internal/occurrences/handlers.go`).

## Goal

The product's core loop: define a routine once, have it appear on the right days
forever, and check it off from a phone.

This milestone is where the `tasks` + `task_occurrences` split is proven. Get the
materialization job right — everything else in the app reuses it.

## Scope

In:

- `subjects` table (schema only; no endpoints and no UI — M3 owns the feature).
  It exists now so `tasks.subject_id` can be a real FK.
- `tasks` and `task_occurrences` + all task endpoints.
- RRULE build/parse/validate, in Go and in TypeScript.
- Materialization job (startup + every 6h + on task create/update).
- Today screen, task list, task detail/edit, complete/skip/reopen.
- History per task.

Out: subjects CRUD, shopping, meals, maintenance/health grouping views.

## Schema delta (migration `0002_tasks.sql`)

`subjects`, `tasks`, `task_occurrences` per `SPEC.md` §7, plus:

```sql
CREATE INDEX task_occurrences_hh_due_status_idx
  ON task_occurrences (household_id, due_on, status);
CREATE INDEX tasks_hh_active_category_idx
  ON tasks (household_id, active, category);
CREATE UNIQUE INDEX task_occurrences_task_due_key
  ON task_occurrences (task_id, due_on);
```

`tasks.rrule` is `text` and nullable — `null` means a one-off task.
`tasks.dtstart` is `date not null`.

## Recurrence

**Storage:** RRULE body only, no `RRULE:` prefix, e.g. `FREQ=WEEKLY;BYDAY=TU,TH`.
**Parsing:** `github.com/teambition/rrule-go`.
**Validation** (`internal/tasks/rrule.go`):

- Reject `FREQ=SECONDLY|MINUTELY|HOURLY`.
- Reject if `COUNT` is absent and the rule yields > 366 occurrences in the 2-year
  window (guard against a rule with no end that explodes).
- Reject an empty or unparseable rule with a field error on `rrule`.
- Always evaluate with `dtstart` as the anchor, in the household timezone.

**Frontend builder** (`web/src/lib/rrule.ts` + `RecurrenceBuilder.svelte`):
presets daily / every N days, weekly with weekday toggles, monthly on day N, and
an end condition (never / until date / after N times). It must produce exactly
the strings the backend accepts, and `humanize(rrule)` must render pt-BR text such
as "toda terça e quinta" and "a cada 2 semanas".

## Materialization job

`internal/occurrences/generator.go`:

- Window: `today - 7d` .. `today + 56d`, computed in the household timezone.
- For each active task with an `rrule`, expand the rule and
  `INSERT ... ON CONFLICT (task_id, due_on) DO NOTHING`.
- For each active task without an `rrule`, insert exactly one occurrence at
  `dtstart`.
- Runs on boot, every 6 hours (ticker), and synchronously after task
  create/update. It must be safe to run concurrently with itself.
- On task update: delete `status = 'pending'` occurrences with `due_on >= today`,
  then regenerate. Never touch past or non-pending occurrences.
- On delete: `active = false`. Do not delete occurrences.
- Never generate occurrences for `active = false` tasks.

Because the window reaches 7 days back, a server that was off for a week
backfills correctly on next boot. Do not invent a separate "catch up" path.

## API

```
GET    /api/v1/tasks?category=&subject_id=&active=true|false|all
POST   /api/v1/tasks
GET    /api/v1/tasks/{id}
PATCH  /api/v1/tasks/{id}
DELETE /api/v1/tasks/{id}                  # soft: active=false

GET    /api/v1/tasks/{id}/occurrences?from=&to=
GET    /api/v1/occurrences?from=&to=&status=&bucket=today|overdue|upcoming
POST   /api/v1/occurrences/{id}/complete   # {note?}
POST   /api/v1/occurrences/{id}/skip       # {note?}
POST   /api/v1/occurrences/{id}/reopen
```

- `complete` sets `status='done'`, `completed_by = session user`, `completed_at = now()`.
- `skip` requires a `note` of at least 3 characters. Skipped occurrences count as
  handled for chores but **not** for maintenance (see `SPEC.md` §11).
- `reopen` is allowed only within 24h of `completed_at`.
- Any occurrence id from another household must be a 404, not a 403.

## UI

- `/` — Today. Three sections in this order: **Atrasadas** (with a `N dias` badge),
  **Hoje**, **Próximos 7 dias**. Each row: checkbox, title, subject/category chip,
  assignee initial. Tap the whole row to complete, tap the title to open the task.
  Optimistic UI: the row disappears immediately, revert with a toast on failure.
- `/tasks` — all active tasks, grouped by category, with a "+" action.
- `/tasks/new` and `/tasks/[id]` — form: title, notes, category, assignee, subject
  (hidden until M3 ships subjects; keep the field, render it disabled with a hint),
  recurrence builder, first occurrence date.
- `/tasks/[id]/history` — past occurrences with status, who and when.
- Empty states: "Nenhuma tarefa para hoje" + button "Criar tarefa".

## Verification

1. Create `FREQ=WEEKLY;BYDAY=MO` with `dtstart` today -> occurrences for every
   Monday in the 56-day window, one per date.
2. Restart the server -> `SELECT count(*)` unchanged (idempotency).
3. Rename the task -> the new title shows everywhere (occurrences do not snapshot
   the title). Past *completed* occurrences keep their status, author and date
   untouched; only future pending occurrences are regenerated.
4. Complete today's occurrence -> disappears from Today, appears in history with
   your name.
5. Skip with a 1-character note -> 400 with `errors: {note: ...}`.
6. Create a task with `FREQ=HOURLY` -> 400 on `rrule`.
7. Log in as the other member -> sees the same tasks, different assignee filter.
8. `make check` green.

## Checklist

- [x] migration 0002 + sqlc regenerated
- [x] rrule parse/validate/expand in Go, unit-tested (valid, invalid, exploding)
- [x] generator: idempotent, transactional per household, tested twice-run
- [x] task CRUD endpoints + occurrence endpoints
- [x] `web/src/lib/rrule.ts` build + humanize, unit-tested
- [x] `RecurrenceBuilder.svelte` used in the task form
- [x] Today screen with three sections, optimistic complete
- [x] task list, task form, history
- [x] empty/loading/error states on every screen
- [x] `make check` green

## Handoff

```
M1 is done on feat/m1-tasks (see Status above). Next milestone: M2, shopping
lists, on branch feat/m2-shopping branched from main.

What M1 leaves in place:
- internal/tasks: rrule.go (Parse/Validate/Expand) and handlers.go (task CRUD).
  The recurrence rules are validated once at the boundary; the generator trusts
  the stored string.
- internal/occurrences: generator.go (Run/SyncTask, advisory lock per household)
  and handlers.go (buckets, complete/skip/reopen). New writes must call
  Generator.SyncTask or the 6h ticker is the only thing that catches up.
- web/src/lib/dates.ts and rrule.ts are the only places that touch calendar
  dates and RRULE strings. Reuse them; do not add Date arithmetic elsewhere.
- docs/decisions/0002 and 0003 explain the recurrence cap and the backfill.

Run `make check` before finishing and update this checklist plus TODO.md.
```

Next: `M2-shopping.md`.