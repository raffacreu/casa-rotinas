# 0006 — Inventory scope and the checkout loop

## Context

M2 avoided quantities with units on purpose. The household then asked for a stock
inventory fed by the shopping list. Without a numeric quantity, checkout could
only mark "tem/acabou", and consumption would be guesswork.

## Decision

- `inventory_items` stores `quantity numeric(12,3)` + a fixed unit, plus location
  and an optional minimum. `inventory_movements` records every change (purchase,
  consume, adjust, initial) with the member and the resulting balance.
- `shopping_items` gains optional `quantity_value`/`unit`; the legacy free-text
  `quantity` stays for compatibility but the UI stops writing it.
- Checkout moves checked items into stock (merge by normalized name + unit) and
  deletes them from the list. "Acabou" zeroes the item and adds it to the newest
  open list, creating "Compras" when necessary.
- Quantities are converted to `float64` only in the transport layer; arithmetic
  happens in Postgres and money stays out of this milestone.

## Consequences

No unit conversion: 500 g and 0.5 kg are different inventory rows. Expiry, lots
and purchasing prices remain out. M5 seed/export must include both new tables.
