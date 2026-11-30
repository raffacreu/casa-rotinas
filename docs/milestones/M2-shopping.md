# M2 — Shopping lists

**Branch:** `feat/m2-shopping`
**Depends on:** M0.
**Read first:** `AGENTS.md`, `SPEC.md` §6 D2, §7.

## Goal

The second most-used screen: a shared list you add to in the kitchen and check
off in the supermarket, from two phones.

Deliberately **not** built on top of `tasks` — different lifecycle, bulk check-off,
and it must never appear in Today.

## Scope

In: lists, items, categories, check/uncheck, archive, polling refresh.

Out: prices, stores, quantities with units beyond free text, recurring lists,
barcode scanning, offline queue.

## Schema delta (migration `0003_shopping.sql`)

`shopping_lists` and `shopping_items` per `SPEC.md` §7, plus:

```sql
CREATE INDEX shopping_items_list_position_idx ON shopping_items (list_id, position);
CREATE INDEX shopping_lists_hh_status_idx ON shopping_lists (household_id, status);
```

`shopping_items.category` is a free-text `text` with a check against a fixed set
(`hortifruti`, `açougue`, `padaria`, `mercearia`, `limpeza`, `higiene`, `pet`,
`outros`) or `null`. Keep it a check constraint, not an enum type — easier to
extend with a migration.

## API

```
GET    /api/v1/shopping-lists?status=open|archived|all
POST   /api/v1/shopping-lists            # {name}
PATCH  /api/v1/shopping-lists/{id}       # {name?, status?}
DELETE /api/v1/shopping-lists/{id}       # only if empty

GET    /api/v1/shopping-lists/{id}/items
POST   /api/v1/shopping-lists/{id}/items # {name, quantity?, category?}
PATCH  /api/v1/items/{id}                # {name?, quantity?, category?, position?}
DELETE /api/v1/items/{id}
POST   /api/v1/items/{id}/check          # -> sets checked_by/checked_at
POST   /api/v1/items/{id}/uncheck
POST   /api/v1/shopping-lists/{id}/clear-checked
```

- New items get `position = max(position)+1` inside the list.
- `check` is idempotent: checking an already-checked item keeps the original
  `checked_by`/`checked_at` and returns 200.
- Deleting a list with items -> 409 with a hint to archive instead.
- Exactly one `status = 'open'` list per household at a time; creating a second
  one is allowed but the UI only surfaces the most recent open list.

## Sync strategy

Polling, not websockets. `web/src/routes/shopping/[id]/+page.svelte` refetches on:
window focus, `visibilitychange`, and a 15s interval while the tab is visible.
The interval is cleared on unmount. Record this in `docs/decisions/` if you
deviate; do not add SSE in this milestone.

## UI

- `/shopping` — the current open list as a big check-off list; a "+" input pinned
  at the bottom for quick add (Enter submits, keeps focus); a "compras" progress
  count `7 de 12`; link to archived lists.
- `/shopping/[id]` — same, plus rename, archive, "limpar marcados".
- Checked items sink to the bottom under a collapsed "no carrinho (7)" group,
  with struck-through text and the checker's initial.
- Category chips group unchecked items in the supermarket view.
- Empty state: "Lista vazia" + "Adicione o primeiro item" with the input focused.
- Mobile: input pinned above the keyboard, whole row tap target >= 44px,
  no accidental check while scrolling (use a real `<button>` per row, not a swipe).

## Verification

1. Add 5 items in browser A; browser B (other member) sees them within 15s.
2. Check an item in A; B shows it checked with A's initial after refresh.
3. `check` twice -> still one `checked_at`, 200 both times.
4. Archive the list -> it leaves `/shopping`, appears under "arquivadas".
5. Delete an archived list that still has items -> 409.
6. `make check` green.

## Checklist

- [ ] migration 0003 + sqlc regenerated
- [ ] list + item CRUD, check/uncheck, clear-checked, archive
- [ ] position handling on add/reorder
- [ ] polling refresh on focus + 15s, cleaned up on unmount
- [ ] shopping screens responsive at 375px and 1280px
- [ ] empty/loading/error states
- [ ] httptest coverage for every endpoint
- [ ] `make check` green

## Handoff

```
Implement milestone M2 of casa-rotinas. Read AGENTS.md, SPEC.md §6 (D2) and
docs/milestones/M2-shopping.md. M0 and M1 are done. Work on branch
feat/m2-shopping. Shopping is independent from tasks — do not reuse the
occurrence model. Run `make check` and update the checklist. Do not start M3.
```

Next: `M3-maintenance-health.md`.