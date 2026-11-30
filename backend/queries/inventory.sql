-- name: CreateInventoryItem :one
INSERT INTO inventory_items (
    id, household_id, name, category, quantity, unit, location, min_quantity, notes, created_by
)
VALUES (
    sqlc.arg(id),
    sqlc.arg(household_id),
    sqlc.arg(name),
    sqlc.narg(category),
    sqlc.arg(quantity),
    sqlc.arg(unit),
    sqlc.narg(location),
    sqlc.narg(min_quantity),
    sqlc.arg(notes),
    sqlc.arg(created_by)
)
RETURNING *;

-- name: GetInventoryItem :one
SELECT * FROM inventory_items
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- name: ListInventoryItems :many
SELECT * FROM inventory_items
WHERE household_id = sqlc.arg(household_id)
  AND (sqlc.narg(category)::text IS NULL OR category = sqlc.narg(category))
  AND (sqlc.narg(location)::text IS NULL OR location = sqlc.narg(location))
  AND (sqlc.narg(search)::text IS NULL OR name ILIKE sqlc.narg(search))
  AND (
      NOT sqlc.arg(low_only)::boolean
      OR quantity = 0
      OR (min_quantity IS NOT NULL AND quantity <= min_quantity)
  )
ORDER BY lower(btrim(name)), unit;

-- name: UpdateInventoryItem :execrows
UPDATE inventory_items
SET name         = sqlc.arg(name),
    category     = sqlc.narg(category),
    location     = sqlc.narg(location),
    min_quantity = sqlc.narg(min_quantity),
    notes        = sqlc.arg(notes),
    updated_by   = sqlc.arg(updated_by),
    updated_at   = now()
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- name: DeleteInventoryItem :execrows
DELETE FROM inventory_items
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- name: SetInventoryQuantity :execrows
UPDATE inventory_items
SET quantity   = sqlc.arg(quantity),
    updated_by = sqlc.arg(updated_by),
    updated_at = now()
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- Checkout merges by the same expression as inventory_items_hh_name_unit_key.
-- name: UpsertInventoryPurchase :one
INSERT INTO inventory_items (id, household_id, name, category, quantity, unit, created_by)
VALUES (
    sqlc.arg(id),
    sqlc.arg(household_id),
    sqlc.arg(name),
    sqlc.narg(category),
    sqlc.arg(quantity),
    sqlc.arg(unit),
    sqlc.arg(created_by)
)
ON CONFLICT (household_id, (lower(btrim(name))), unit)
DO UPDATE SET
    quantity   = inventory_items.quantity + EXCLUDED.quantity,
    category   = COALESCE(EXCLUDED.category, inventory_items.category),
    updated_by = EXCLUDED.created_by,
    updated_at = now()
RETURNING *;

-- name: InsertInventoryMovement :one
INSERT INTO inventory_movements (
    id, household_id, inventory_item_id, delta, quantity_after, reason, note, created_by
)
VALUES (
    sqlc.arg(id),
    sqlc.arg(household_id),
    sqlc.arg(inventory_item_id),
    sqlc.arg(delta),
    sqlc.arg(quantity_after),
    sqlc.arg(reason),
    sqlc.arg(note),
    sqlc.arg(created_by)
)
RETURNING *;

-- name: ListInventoryMovements :many
SELECT m.id,
       m.inventory_item_id,
       m.delta,
       m.quantity_after,
       m.reason,
       m.note,
       m.created_at,
       m.created_by,
       u.display_name AS created_by_name
FROM inventory_movements m
JOIN users u ON u.id = m.created_by
WHERE m.household_id = sqlc.arg(household_id)
  AND m.inventory_item_id = sqlc.arg(inventory_item_id)
ORDER BY m.created_at DESC, m.id DESC
LIMIT 100;
