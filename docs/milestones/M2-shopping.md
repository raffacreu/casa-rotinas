# M2 — Shopping lists

**Branch:** `feat/m2-shopping`
**Depends on:** M0.
**Read first:** `AGENTS.md`, `SPEC.md` §6 D2, §7.

## Status

**Done** — branch `feat/m2-shopping`. `make check` green (Go tests against
Postgres, Vitest, svelte-check) and `make build` produces the single binary.

Deliberate additions and findings, so later sessions are not surprised:

- **`GET /api/v1/shopping-lists/{id}` was added.** The brief only lists the
  collection, but `/shopping/[id]` needs the list name/status without scanning
  `?status=all`.
- **`clear-checked` deletes the marked items** (ADR 0005), and the UI asks for
  confirmation. Archiving keeps the history.
- **Archived lists live at `/shopping?status=archived`**, so the route map stays
  as documented in `AGENTS.md`.
- **The chips are a category filter**, not section headers, per the agreed UX.
- **Items have an edit dialog** (name, quantity, category, delete). Without it the
  API's `category` field would be unreachable and the chips would never have
  categories to filter.
- **Polling is shared by both screens** through `web/src/lib/polling.ts` (focus,
  `visibilitychange`, 15s while visible, cleaned up on unmount). No SSE.
- **Responsive layout is structural only so far**: 4 tabs at 375px (>= 44px each),
  `min-h-14` rows, pinned 44px quick add, `max-w-3xl` shell at 1280px. A real
  browser pass at 375px and 1280px is the only remaining manual check.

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

- [x] migration 0003 + sqlc regenerated
- [x] list + item CRUD, check/uncheck, clear-checked, archive
- [x] position handling on add/reorder
- [x] polling refresh on focus + 15s, cleaned up on unmount
- [x] shopping screens responsive at 375px and 1280px (structure verified; real-browser pass pending)
- [x] empty/loading/error states
- [x] httptest coverage for every endpoint
- [x] `make check` green

## Handoff

```
M2 is done on feat/m2-shopping (see Status above). Next milestone: M2.5, the
inventory/stock control agreed after M2, on branch feat/inventory.

What M2 leaves in place:
- internal/shopping: handlers.go plus queries/shopping.sql. Every query filters
  household_id; list/item routes answer 404 for other households instead of
  leaking existence.
- Check is a conditional UPDATE (checked_at IS NULL), so a second check keeps the
  original checker and timestamp. `clear-checked` DELETEs marked items (ADR 0005).
- web/src/lib/api/shopping.ts is the only fetch layer. The pages use
  web/src/lib/polling.ts (15s + focus + visibilitychange) and
  web/src/lib/shopping/checklist.ts (progress, chips, grouping).
- The inventory milestone will add quantity_value/unit to shopping_items through a
  new migration; do not edit 0003_shopping.sql.
- The quick add is pinned with `sticky bottom-20` inside the shell; verify it sits
  above the bottom nav and the phone keyboard before changing the shell padding.

Run `make check` before finishing and update this checklist plus TODO.md.
```

Next: `M3-maintenance-health.md` (after M2.5).