# SPEC — casa-rotinas

Product specification for the household routine manager. Companion files:
`AGENTS.md` (engineering contract) and `docs/milestones/M*.md` (slice briefs).

Status: MVP in progress. Last structural review: 2026-11-30.

---

## 1. Problem

Two people share a house. Chores, shopping, maintenance, pets and meals are
tracked in memory, in chat messages, or not at all. Nothing tells you what is due
today, who did it last, or when the water filter was last changed.

Existing apps are either too heavy (project management for a household), too
single-player, or cloud-only with a subscription. We want a small app that lives
on our own machine, opens instantly on a phone, and answers one question well:
**what needs to happen today?**

## 2. Goals

1. A shared source of truth for recurring household work, visible to both members.
2. "What's due today" answered in one screen, in under two seconds on a phone.
3. Recorrence that expresses real life: every Tuesday and Thursday, first of the
   month, every 6 months.
4. Run at home, one binary, one database, no external service required.
5. Add a household later without rewriting the data model.

## 3. Non-goals (MVP)

- Finances / bill tracking. Deferred to v2 (schema does not block it).
- Push notifications, email, WhatsApp or Telegram. In-app only.
- Native mobile apps, offline mutation queue, real-time collaborative editing.
- Multi-language UI. `pt-BR` only.
- File/image upload, attachments, OCR of receipts.
- Public signup. New members join by invitation.
- Chore rotation fairness scoring, points, gamification.

## 4. Users and tenancy

- **Household** — the tenant. Has a name, a timezone (default `America/Sao_Paulo`)
  and members.
- **Member** — a user with a role: `owner` (one per household) or `member`.
- **User** — global, identified by lowercased unique email + password. A user
  belongs to exactly one household in MVP (the schema allows more; do not build it).

First run with an empty database exposes `/setup`: it creates the household and its
owner. Every other account is created by accepting an invitation. Access to a
household is strictly derived from the session — never from a client-supplied id.

## 5. Core model

### 5.1 Tasks and occurrences

A **task** is a template: title, category, optional assignee, optional subject,
optional recurrence rule. An **occurrence** is a concrete instance with a due date
and a status.

This split is the backbone of the app. It means:

- One-off tasks and recurring tasks share the same code path (a one-off task is a
  task with no `rrule`, materialized as a single occurrence).
- "What's due today" is a single indexed `WHERE` on `task_occurrences`.
- History is real data, not recomputed: a completed occurrence keeps who did it and
  when, even if the task is later edited or deactivated.

Occurrences are **materialized** by an idempotent job, 7 days back and 56 days
forward. Editing a task deletes only its *future pending* occurrences and
regenerates them; past and completed occurrences are immutable.

### 5.2 Subjects

A **subject** is the thing a task is about: a person, a pet, an appliance, other.
It lets maintenance (the water filter) and health (the dog's vaccine) reuse the
same task machinery instead of growing separate tables.

### 5.3 Recurrence

`tasks.rrule` holds an RFC 5545 RRULE body without the `RRULE:` prefix, e.g.
`FREQ=WEEKLY;BYDAY=TU,TH`. `tasks.dtstart` (a `date`) anchors it.

The frontend ships a **builder**, not a text field: presets for daily, weekly
(weekday toggles), monthly (day-of-month) and "every N weeks", plus an end
condition (never / on date / after N times). The backend validates by parsing with
`rrule-go` and rejecting rules that yield more than 366 occurrences in two years.

`FREQ=SECONDLY`, `MINUTELY` and `HOURLY` are rejected.

## 6. Domains

Each domain lists user stories and acceptance criteria. All screens are `pt-BR`.

### D1 — Chores (`category = chore`)

- As a member, I see today's chores and overdue ones first.
- As a member, I mark a chore as done (records who and when) or skipped (records
  why, optional).
- As a member, I reuse a preset: "limpeza semanal", "lixo", "louça".

**Acceptance:** creating `FREQ=WEEKLY;BYDAY=MO` starting today produces an
occurrence for each Monday inside the window exactly once, even after the server
restarts mid-job.

### D2 — Shopping and stock (independent of tasks)

- As a member, I add items to the shared list from my phone, in one tap.
- As a member, I see who added each item and who checked it off.
- As a member, I archive a finished list; items stay queryable.
- As a member, I turn the checked items into stock when I get home, keeping the
  list ready to reuse.
- As a member, I keep the pantry inventory with quantity, unit, location and an
  optional minimum; when something runs out it goes back to the open list.

**Acceptance:** two sessions (two browsers) see the same list after a reload; an
item checked in one shows as checked in the other; checking out merges the bought
quantities into stock exactly once. Stock is scoped per household and every
movement records who changed the balance.

### D3 — Home maintenance (`category = maintenance`, `subject.kind = appliance`)

- As a member, I record things like "trocar filtro da caixa d'água — a cada 6 meses".
- As a member, I see what is due, what is overdue by how many days, and when it was
  last done.
- As a member, I see the maintenance history of a specific appliance.

**Acceptance:** a task with `dtstart` 400 days ago and `FREQ=MONTHLY;INTERVAL=6`
shows the correct number of missed occurrences (past pending ones are surfaced as
overdue, not silently dropped).

### D4 — Health and pets (`category = health`, `subject.kind = person | pet`)

- As a member, I track medication, vaccines, vet visits and checkups per subject.
- As a member, I see "próximos 30 dias" for a given subject.

**Acceptance:** a subject page lists that subject's upcoming and past occurrences
only, with no leakage from other subjects or households.

### D5 — Meals

- As a member, I keep a small recipe book (title, servings, ingredients, steps).
- As a member, I fill a weekly plan by slot (breakfast / lunch / dinner / snack).
- As a member, I copy last week's plan into this week.

**Acceptance:** a plan entry can be a recipe reference or free text; deleting a
recipe keeps existing plan entries as free text.

### v2 — Finances (out of scope now)

Recurring bills with due date, amount, payer and paid state; monthly totals.
The MVP must not add columns "just in case", except where noted in §7.

## 7. Data model

All tables carry `created_at timestamptz not null default now()`. `household_id`
is `not null references households(id) on delete cascade` unless stated otherwise.

| Table | Key columns |
| --- | --- |
| `households` | `id`, `name`, `timezone text not null default 'America/Sao_Paulo'`, `created_at` |
| `users` | `id`, `email text` (unique index on `lower(email)`), `password_hash text`, `display_name`, `created_at`, `updated_at` |
| `household_members` | `household_id`, `user_id`, `role` in (`owner`,`member`), `joined_at`; PK (`household_id`,`user_id`) |
| `invitations` | `id`, `household_id`, `email`, `token_hash`, `invited_by`, `expires_at`, `accepted_at` |
| `sessions` | `id`, `user_id` (no household_id), `token_hash`, `user_agent`, `expires_at`, `last_seen_at` |
| `subjects` | `id`, `household_id`, `name`, `kind` in (`person`,`pet`,`appliance`,`other`), `notes` |
| `tasks` | `id`, `household_id`, `title`, `notes`, `category` in (`chore`,`maintenance`,`health`,`other`), `assignee_id ?`, `subject_id ?`, `rrule ?`, `dtstart date not null`, `due_time ?`, `active bool`, `created_by` |
| `task_occurrences` | `id`, `household_id`, `task_id`, `due_on date`, `status` in (`pending`,`done`,`skipped`), `completed_by ?`, `completed_at ?`, `note`; unique (`task_id`,`due_on`) |
| `shopping_lists` | `id`, `household_id`, `name`, `status` in (`open`,`archived`), `created_by`, `archived_at ?` |
| `shopping_items` | `id`, `household_id`, `list_id`, `name`, `quantity text ?`, `quantity_value numeric(12,3) ?`, `unit ?`, `category ?`, `position int`, `checked_by ?`, `checked_at ?`, `created_by` |
| `inventory_items` | `id`, `household_id`, `name`, `category ?`, `quantity numeric(12,3)`, `unit`, `location ?`, `min_quantity numeric(12,3) ?`, `notes`, `created_by`, `updated_by ?`, `updated_at` |
| `inventory_movements` | `id`, `household_id`, `inventory_item_id`, `delta numeric(12,3)`, `quantity_after numeric(12,3)`, `reason` in (`purchase`,`consume`,`adjust`,`discard`,`initial`), `note`, `created_by` |
| `recipes` | `id`, `household_id`, `title`, `servings int ?`, `ingredients jsonb`, `steps jsonb`, `notes` |
| `meal_plan_entries` | `id`, `household_id`, `plan_date date`, `slot` in (`breakfast`,`lunch`,`dinner`,`snack`), `recipe_id ?`, `free_text ?`; unique (`household_id`,`plan_date`,`slot`) |

Indexes that must exist: `task_occurrences(household_id, due_on, status)`,
`tasks(household_id, active, category)`, `shopping_items(list_id, position)`.

Deleting a task sets `active = false`; it never deletes occurrences. Deleting a
subject detaches tasks (`subject_id = null`).

## 8. API surface (summary)

Full details live in the milestone brief that introduces each group.

```
POST   /api/v1/setup                       # only when no users exist
POST   /api/v1/auth/login | logout
GET    /api/v1/me
GET    /api/v1/household
PATCH  /api/v1/household
POST   /api/v1/invitations
POST   /api/v1/invitations/{token}/accept

GET|POST      /api/v1/subjects
PATCH|DELETE  /api/v1/subjects/{id}

GET|POST      /api/v1/tasks
GET|PATCH|DELETE /api/v1/tasks/{id}
GET           /api/v1/tasks/{id}/occurrences
GET           /api/v1/occurrences?from=&to=&status=
POST          /api/v1/occurrences/{id}/complete | skip | reopen

GET|POST      /api/v1/shopping-lists
PATCH|DELETE  /api/v1/shopping-lists/{id}
GET|POST      /api/v1/shopping-lists/{id}/items
PATCH|DELETE  /api/v1/items/{id}
POST          /api/v1/items/{id}/check | uncheck

GET|POST      /api/v1/inventory
GET|PATCH|DELETE /api/v1/inventory/{id}
POST          /api/v1/inventory/{id}/consume | adjust | finish
GET           /api/v1/inventory/{id}/movements
POST          /api/v1/shopping-lists/{id}/checkout

GET|POST      /api/v1/recipes
GET|PATCH|DELETE /api/v1/recipes/{id}
GET           /api/v1/meal-plan?from=&to=
PUT|DELETE    /api/v1/meal-plan/{date}/{slot}
```

## 9. Cross-cutting behaviour

- **Auth:** email + password, Argon2id (64 MB, 3 iterations, 2 lanes). Session
  cookie `sid`, 30-day sliding expiry, token stored hashed. Login is rate limited
  per IP (in-memory token bucket). Invitations expire in 7 days and are single use.
- **Timezone:** all calendar logic uses `households.timezone`. `due_on` is a date,
  never a timestamp. A task due "today at 18:00" is `due_on = today`,
  `due_time = 18:00`.
- **Overdue:** `due_on < today` and `status = 'pending'`, in household timezone.
- **Notifications:** none. The home screen shows a badge count for overdue items.
- **Backup:** `make backup` produces a timestamped `pg_dump` in `./backups/`.
  Documented in README; restore is `psql < file`.

## 10. Milestones

| # | Scope | Done when |
| --- | --- | --- |
| M0 | Foundation: compose, migrations, auth, household, SPA shell, backup | Both members log in to the same household; `make check` green |
| M1 | Tasks + RRULE + occurrence job + Today screen + complete/skip | A weekly chore appears on its own and is completed from a phone |
| M2 | Shopping lists and items | Shared list stays in sync across two browsers |
| M2.5 | Inventory fed by the shopping list | Checkout fills the pantry; "acabou" returns to the list |
| M3 | Subjects + maintenance + health views | Overdue maintenance with "last done" is visible per appliance |
| M4 | Recipes + weekly meal plan | A full week is planned and copied from last week |
| M5 | PWA, export, seed, polish | Installs to the home screen; read-only offline works |

Detailed briefs: `docs/milestones/M0-foundation.md` ... `M5-polish.md`.

## 11. Open questions

- Should skipped occurrences count as "done" for maintenance intervals? Current
  decision: **no** — a skipped maintenance task stays visible as overdue until it
  is actually done. Revisit after real use.
- Should the shopping list be a special case of tasks? Current decision: **no** —
  different lifecycle (many items, bulk check-off) and it would pollute the Today
  screen.
- Should inventory convert units (500 g ↔ 0.5 kg)? Current decision: **no** —
  different units are different rows; conversion adds density/rounding questions
  the household does not need yet.
- Multi-device conflict on `meal_plan_entries` uses last-write-wins. Acceptable for
  two users; revisit if it bites.