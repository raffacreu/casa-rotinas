# M1 — Tasks, recurrence and Today

**Branch:** `feat/m1-tasks`
**Depends on:** M0 (auth, household, shell).
**Read first:** `AGENTS.md`, `SPEC.md` §5 (core model), §6 D1, §7, §9.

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

- [ ] migration 0002 + sqlc regenerated
- [ ] rrule parse/validate/expand in Go, unit-tested (valid, invalid, exploding)
- [ ] generator: idempotent, transactional per household, tested twice-run
- [ ] task CRUD endpoints + occurrence endpoints
- [ ] `web/src/lib/rrule.ts` build + humanize, unit-tested
- [ ] `RecurrenceBuilder.svelte` used in the task form
- [ ] Today screen with three sections, optimistic complete
- [ ] task list, task form, history
- [ ] empty/loading/error states on every screen
- [ ] `make check` green

## Handoff

```
Implement milestone M1 of casa-rotinas. Read AGENTS.md, SPEC.md §5-§7 and
docs/milestones/M1-tasks.md. M0 is already done (auth + household + SPA shell).
Work on branch feat/m1-tasks. Focus on correctness of the occurrence
materialization job and the RRULE builder. Run `make check` and update the
checklist. Do not start M2.
```

Next: `M2-shopping.md`.