# M4 — Recipes and weekly meal plan

**Branch:** `feat/m4-meals`
**Depends on:** M0. Independent from tasks and subjects.
**Read first:** `AGENTS.md`, `SPEC.md` §6 D5, §7.

## Goal

Stop the daily "o que a gente vai comer?" at 18h. A small recipe book and a week
grid you fill in a couple of minutes — and copy to next week in one click.

## Scope

In: recipe CRUD, weekly plan grid, free-text entries, copy previous week, print CSS.

Out: nutrition, shopping-list generation from a recipe (v2 candidate — do **not**
build it here, see `SPEC.md` §11), images, recipe import from URL.

## Schema delta (migration `0005_meals.sql`)

`recipes` and `meal_plan_entries` per `SPEC.md` §7, plus:

```sql
CREATE UNIQUE INDEX meal_plan_hh_date_slot_key
  ON meal_plan_entries (household_id, plan_date, slot);
CREATE INDEX recipes_hh_title_idx ON recipes (household_id, lower(title));
```

`ingredients` and `steps` are `jsonb` arrays of strings
(`["2 ovos", "1 xícara de farinha"]`). Do not normalize into child tables.
`recipe_id` has `ON DELETE SET NULL` so deleting a recipe keeps the plan entry as
free text — the handler must copy the recipe title into `free_text` before deleting.

## API

```
GET    /api/v1/recipes?q=
POST   /api/v1/recipes            # {title, servings?, ingredients, steps, notes?}
GET    /api/v1/recipes/{id}
PATCH  /api/v1/recipes/{id}
DELETE /api/v1/recipes/{id}       # plan entries keep the title as free_text

GET    /api/v1/meal-plan?from=YYYY-MM-DD&to=YYYY-MM-DD   # <= 31 days
PUT    /api/v1/meal-plan/{date}/{slot}   # {recipe_id?} or {free_text?}, exactly one
DELETE /api/v1/meal-plan/{date}/{slot}
POST   /api/v1/meal-plan/copy            # {from_week_start, to_week_start}
```

- `PUT` on an occupied slot overwrites (last write wins, per `SPEC.md` §11).
- `copy` skips target slots that already have an entry unless `overwrite: true`.
- Week starts on **Monday**, computed in the household timezone.

## UI

- `/meals` — the week grid. Desktop: 7 columns × 4 slots. Mobile: one day per
  card in a vertical scroll, with a day-strip selector at the top; the same data,
  no horizontal scroll.
- Empty cell -> tap opens a sheet: search recipes, pick one, or type free text.
- Header actions: "semana anterior/próxima", "copiar semana passada", "imprimir".
- `/meals/recipes` — list with search; `/meals/recipes/new` and `/[id]` — editor
  with dynamic ingredient/step rows (add/remove, no drag and drop).
- Print CSS (`@media print`): hide nav, one page per week, readable 11pt.
- Empty state: "Nenhum prato planejado" + "Escolher receita".

## Verification

1. Create a recipe with 3 ingredients and 2 steps; it appears in the picker.
2. Fill Monday lunch with that recipe; reload -> persisted.
3. Copy week A to week B -> 4 slots copied; running again with `overwrite: false`
   changes nothing and reports `skipped: 4`.
4. Delete the recipe -> plan entry still shows the title as free text.
5. `PUT` a date outside the 31-day range -> 400.
6. Print preview of `/meals` hides the nav.
7. `make check` green.

## Checklist

- [ ] migration 0005 + sqlc regenerated
- [ ] recipe CRUD with jsonb arrays validated (non-empty strings, max 50 items)
- [ ] meal plan get/put/delete + copy with overwrite flag
- [ ] week grid responsive (desktop columns / mobile cards)
- [ ] recipe picker sheet + free text
- [ ] print stylesheet
- [ ] empty/loading/error states
- [ ] `make check` green

## Handoff

```
Implement milestone M4 of casa-rotinas. Read AGENTS.md, SPEC.md §6 (D5) and
docs/milestones/M4-meals.md. M0-M3 are done. Meals are independent from tasks and
shopping; do not wire shopping-list generation from recipes (out of scope).
Work on branch feat/m4-meals. Run `make check` and update the checklist.
Do not start M5.
```

Next: `M5-polish.md`.