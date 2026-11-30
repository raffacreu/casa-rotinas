# M3 — Subjects, maintenance and health

**Branch:** `feat/m3-subjects`
**Depends on:** M1 (tasks + occurrences). The `subjects` table already exists.
**Read first:** `AGENTS.md`, `SPEC.md` §5.2, §6 D3/D4, §7.

## Goal

Turn the generic task engine into two things people actually reason about: "the
house's things that need servicing" and "the beings that need care". No new task
machinery — only a subject layer, its screens and the overdue maths.

## Scope

In:

- `subjects` CRUD (the table landed in M1).
- Task form: real subject picker (currently a disabled placeholder).
- `/subjects` list and `/subjects/[id]` detail.
- Maintenance view: due soon, overdue with day count, last done.
- Health view: upcoming 30 days per subject, past care history.
- Today screen: show the subject chip on occurrences.

Out: photos, documents, vet contacts, cost per maintenance, reminders.

## Schema delta (migration `0004_subjects_refine.sql`)

Only what is genuinely needed:

```sql
ALTER TABLE subjects ADD COLUMN archived_at timestamptz;
CREATE INDEX subjects_hh_kind_idx ON subjects (household_id, kind) WHERE archived_at IS NULL;
CREATE INDEX task_occurrences_hh_task_status_idx ON task_occurrences (task_id, status);
```

Nothing else. Do not add subject-specific columns to `tasks`.

## Derived queries (no new tables)

- **Last done** for a task: `max(task_occurrences.completed_at)` where
  `status = 'done'`.
- **Days overdue**: `today - min(due_on)` over `pending` occurrences, in household
  timezone. Compute in SQL using the household's timezone, not in Go from `now()`.
- **Next due**: `min(due_on)` over `pending` with `due_on >= today`.

Expose these as fields on the subject detail payload, not as separate endpoints:

```json
{
  "subject": { "id": "...", "name": "Filtro da caixa d'água", "kind": "appliance" },
  "stats": { "due_today": 0, "overdue": 2, "days_overdue_max": 41, "next_due_on": "2026-12-04" },
  "tasks": [ { "...task": "...", "last_done_at": "2026-06-02T18:20:00Z", "next_due_on": "2026-12-04" } ]
}
```

## API

```
GET    /api/v1/subjects?kind=&include_archived=
POST   /api/v1/subjects             # {name, kind, notes?}
GET    /api/v1/subjects/{id}        # includes stats + tasks + recent occurrences
PATCH  /api/v1/subjects/{id}
DELETE /api/v1/subjects/{id}        # archived_at = now(); detaches tasks (subject_id = null)
```

- Deleting a subject must **detach**, not cascade-delete tasks (see `SPEC.md` §7).
- `kind` is immutable after creation; changing it is a 400.
- `/api/v1/tasks?subject_id=` already exists from M1; verify it filters correctly.

## UI

- `/subjects` — grouped tabs: **Pessoas**, **Pets**, **Casa**. Each card shows
  name, next due in plain pt-BR ("em 3 dias", "atrasado há 41 dias") and a count.
  "Casa" is the maintenance view; "Pessoas"/"Pets" are the health view.
- `/subjects/[id]` — header with kind icon and name; "próximos 30 dias" list;
  "histórico" list (completed occurrences, newest first, paginated by 20); the
  task list with "última vez: 2 de junho" under each.
- Task form: enable the subject field; grouped `<select>` by kind, plus "novo
  assunto" inline creation.
- Today: subject name as a chip on maintenance/health rows.
- Empty states: "Nenhum item da casa cadastrado" + "Cadastrar item".

## Verification

1. Create subject `Filtro da caixa d'água` (kind `appliance`) and a task
   `FREQ=MONTHLY;INTERVAL=6` with `dtstart` 400 days ago.
2. Subject detail shows overdue occurrences and the correct `days_overdue_max`.
3. Complete the current one -> "última vez: hoje", next due moves 6 months ahead,
   remaining overdue ones still listed (they are real, not regenerated).
4. Delete the subject -> 200, tasks survive with `subject_id = null`, and they
   still show on Today without a subject chip.
5. Create a pet subject and a vaccine task; `/subjects` "Pets" tab lists it; a
   person's tab must not.
6. `make check` green.

## Checklist

- [ ] migration 0004 + sqlc regenerated
- [ ] subject CRUD with archive semantics and task detachment
- [ ] stats computed in SQL in the household timezone
- [ ] subject detail payload with tasks + last_done + next_due
- [ ] `/subjects` grouped by kind, `/subjects/[id]` with history
- [ ] subject picker wired in the task form
- [ ] Today shows subject chips
- [ ] empty/loading/error states
- [ ] `make check` green

## Handoff

```
Implement milestone M3 of casa-rotinas. Read AGENTS.md, SPEC.md §5.2 and §6 (D3,
D4), and docs/milestones/M3-maintenance-health.md. M0-M2 are done. The subjects
table already exists in the schema; this milestone adds its API and screens.
Work on branch feat/m3-subjects. Reuse the task/occurrence engine — do not build
a parallel model. Run `make check` and update the checklist. Do not start M4.
```

Next: `M4-meals.md`.